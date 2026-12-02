package ant

import (
	"context"
	"fmt"
	"sync"
	"time"
)

const (
	hrChannel      byte = 0
	trainerChannel byte = 1
)

// Radio manages a single ANT+ USB stick and multiplexes channels across HR and Smart Trainer sources.
type Radio struct {
	open       Opener
	resetDelay time.Duration

	mu         sync.Mutex
	tr         Transport
	scanActive bool
	nextID     uint64
	scanSubs   map[uint64]chan Frame
	chSubs     map[byte]chan Frame
}

// NewRadio creates an ANT+ Radio backed by the default Linux usbfs opener.
func NewRadio() *Radio {
	return &Radio{
		open:       OpenUSBStick,
		resetDelay: 250 * time.Millisecond,
		scanSubs:   make(map[uint64]chan Frame),
		chSubs:     make(map[byte]chan Frame),
	}
}

// NewRadioWithOpener creates an ANT+ Radio with a custom Transport opener (useful for testing).
func NewRadioWithOpener(open Opener) *Radio {
	return &Radio{
		open:       open,
		resetDelay: 10 * time.Millisecond,
		scanSubs:   make(map[uint64]chan Frame),
		chSubs:     make(map[byte]chan Frame),
	}
}

// HRSource returns a domain.HeartRateSource backed by this Radio (Channel 0).
func (r *Radio) HRSource() *Source {
	return &Source{radio: r}
}

// TrainerSource returns a domain.TrainerSource backed by this Radio (Channel 1).
func (r *Radio) TrainerSource() *TrainerSource {
	return &TrainerSource{radio: r}
}

// Close shuts down the underlying ANT+ USB transport and all active channels.
func (r *Radio) Close() error {
	r.mu.Lock()
	tr := r.tr
	r.tr = nil
	r.scanActive = false
	for id, ch := range r.scanSubs {
		close(ch)
		delete(r.scanSubs, id)
	}
	for c, ch := range r.chSubs {
		close(ch)
		delete(r.chSubs, c)
	}
	r.mu.Unlock()

	if tr != nil {
		return tr.Close()
	}
	return nil
}

func (r *Radio) ensureTransportLocked(ctx context.Context) (Transport, error) {
	if r.tr != nil {
		return r.tr, nil
	}
	tr, err := r.open(ctx)
	if err != nil {
		return nil, err
	}

	if _, err := tr.Write(cmdResetSystem()); err != nil {
		_ = tr.Close()
		return nil, fmt.Errorf("ant: reset system: %w", err)
	}
	if r.resetDelay > 0 {
		select {
		case <-time.After(r.resetDelay):
		case <-ctx.Done():
			_ = tr.Close()
			return nil, ctx.Err()
		}
	}
	if _, err := tr.Write(cmdSetNetworkKey(0)); err != nil {
		_ = tr.Close()
		return nil, fmt.Errorf("ant: set network key: %w", err)
	}

	r.tr = tr
	go r.readLoop(tr)
	return tr, nil
}

func (r *Radio) readLoop(tr Transport) {
	readFrames(context.Background(), tr, func(f Frame) {
		if f.MsgID != msgBroadcastData && f.MsgID != msgAcknowledgedData {
			return
		}
		if len(f.Payload) == 0 {
			return
		}
		chNum := f.Payload[0] & 0x0F

		r.mu.Lock()
		if r.tr != tr {
			r.mu.Unlock()
			return
		}
		if r.scanActive {
			for _, sub := range r.scanSubs {
				select {
				case sub <- f:
				default:
				}
			}
		}
		if sub, ok := r.chSubs[chNum]; ok {
			select {
			case sub <- f:
			default:
			}
		}
		r.mu.Unlock()
	})

	r.mu.Lock()
	if r.tr == tr {
		r.tr = nil
		r.scanActive = false
		for id, ch := range r.scanSubs {
			close(ch)
			delete(r.scanSubs, id)
		}
		for c, ch := range r.chSubs {
			close(ch)
			delete(r.chSubs, c)
		}
	}
	r.mu.Unlock()
}

func (r *Radio) subscribeScan(ctx context.Context) (<-chan Frame, func(), error) {
	r.mu.Lock()
	defer r.mu.Unlock()

	tr, err := r.ensureTransportLocked(ctx)
	if err != nil {
		return nil, nil, err
	}

	if !r.scanActive {
		cmds := [][]byte{
			cmdAssignChannel(0, 0x00, 0),
			cmdSetChannelID(0, 0, 0, 0), // wildcard all ANT+ device types
			cmdSetChannelRFFreq(0, antPlusRFFreq),
			cmdSetChannelTimeout(0, 0xFF),
			cmdLibConfig(libConfigAll),
			cmdOpenRxScanMode(),
		}
		for _, cmd := range cmds {
			if _, err := tr.Write(cmd); err != nil {
				return nil, nil, fmt.Errorf("ant: start rx scan: %w", err)
			}
		}
		r.scanActive = true
	}

	r.nextID++
	id := r.nextID
	ch := make(chan Frame, 32)
	r.scanSubs[id] = ch

	var once sync.Once
	cancel := func() {
		once.Do(func() {
			r.mu.Lock()
			if sub, ok := r.scanSubs[id]; ok {
				delete(r.scanSubs, id)
				close(sub)
			}
			var closeTr Transport
			if len(r.scanSubs) == 0 && r.scanActive {
				r.scanActive = false
				if r.tr != nil {
					_, _ = r.tr.Write(cmdCloseChannel(0))
				}
			}
			if len(r.scanSubs) == 0 && len(r.chSubs) == 0 && r.tr != nil {
				closeTr = r.tr
				r.tr = nil
			}
			r.mu.Unlock()
			if closeTr != nil {
				_ = closeTr.Close()
			}
		})
	}
	return ch, cancel, nil
}

func (r *Radio) openChannel(ctx context.Context, chNum byte, deviceNum uint16, deviceType byte, period uint16) (<-chan Frame, func(), error) {
	r.mu.Lock()
	defer r.mu.Unlock()

	tr, err := r.ensureTransportLocked(ctx)
	if err != nil {
		return nil, nil, err
	}

	if r.scanActive {
		r.scanActive = false
		_, _ = tr.Write(cmdCloseChannel(0))
		for id, sub := range r.scanSubs {
			close(sub)
			delete(r.scanSubs, id)
		}
	}

	if old, ok := r.chSubs[chNum]; ok {
		close(old)
		delete(r.chSubs, chNum)
		_, _ = tr.Write(cmdCloseChannel(chNum))
	}

	cmds := [][]byte{
		cmdAssignChannel(chNum, 0x00, 0),
		cmdSetChannelID(chNum, deviceNum, deviceType, 0),
		cmdSetChannelPeriod(chNum, period),
		cmdSetChannelRFFreq(chNum, antPlusRFFreq),
		cmdSetChannelTimeout(chNum, 0xFF),
		cmdOpenChannel(chNum),
	}
	for _, cmd := range cmds {
		if _, err := tr.Write(cmd); err != nil {
			return nil, nil, fmt.Errorf("ant: open channel %d: %w", chNum, err)
		}
	}

	ch := make(chan Frame, 32)
	r.chSubs[chNum] = ch

	var once sync.Once
	cancel := func() {
		once.Do(func() {
			r.mu.Lock()
			if sub, ok := r.chSubs[chNum]; ok && sub == ch {
				delete(r.chSubs, chNum)
				close(sub)
				if r.tr != nil {
					_, _ = r.tr.Write(cmdCloseChannel(chNum))
				}
			}
			var closeTr Transport
			if len(r.scanSubs) == 0 && len(r.chSubs) == 0 && r.tr != nil {
				closeTr = r.tr
				r.tr = nil
			}
			r.mu.Unlock()
			if closeTr != nil {
				_ = closeTr.Close()
			}
		})
	}
	return ch, cancel, nil
}
