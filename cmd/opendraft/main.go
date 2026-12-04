package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"log/slog"
	"net"
	"os"
	"os/signal"
	"strconv"
	"syscall"
	"time"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/bfarka/opendraft/internal/app"
	"github.com/bfarka/opendraft/internal/config"
	"github.com/bfarka/opendraft/internal/domain"
	"github.com/bfarka/opendraft/internal/fan/shelly"
	"github.com/bfarka/opendraft/internal/hr/ant"
	"github.com/bfarka/opendraft/internal/hr/ble"
	"github.com/bfarka/opendraft/internal/hr/multi"
	"github.com/bfarka/opendraft/internal/logging"
	"github.com/bfarka/opendraft/internal/state"
	"github.com/bfarka/opendraft/internal/telemetry"
	"github.com/bfarka/opendraft/internal/tui"
	"github.com/bfarka/opendraft/internal/version"
	"github.com/bfarka/opendraft/internal/web"
	"github.com/bfarka/opendraft/internal/workout"
)

func main() {
	if err := run(os.Args[1:]); err != nil {
		fmt.Fprintf(os.Stderr, "opendraft: %v\n", err)
		os.Exit(1)
	}
}

func run(args []string) error {
	fs := flag.NewFlagSet("opendraft", flag.ContinueOnError)
	cfgPathFlag := fs.String("config", "", "path to config JSON file")
	mockFlag := fs.Bool("mock", false, "use simulated BLE HR and Shelly dimmer devices (no hardware required)")
	webAddrFlag := fs.String("web-addr", ":8081", "HTTP address for local WebUI (empty to disable)")
	webPortFlag := fs.Int("web-port", 0, "TCP port for local WebUI (overrides config web_port; 0 disables)")
	headlessFlag := fs.Bool("headless", false, "run without TUI (serves WebUI and auto-connects saved/mock devices)")
	debugScanFlag := fs.Bool("debug-scan", false, "run a 5s diagnostic BLE + mDNS scan and print raw results")
	debugHRFlag := fs.Bool("debug-hr", false, "scan for first BLE HR monitor, connect, and print BPM for 10s")
	otelEnabledFlag := fs.Bool("otel-enabled", false, "enable OpenTelemetry ingestion on startup")
	otelEndpointFlag := fs.String("otel-endpoint", "", "OTLP/HTTP base endpoint URL (e.g. https://<env>.live.dynatrace.com/api/v2/otlp)")
	otelIntervalFlag := fs.Int("otel-interval", 0, "OTLP metric export interval in seconds (default 2)")
	if err := fs.Parse(args); err != nil {
		return err
	}

	var webAddrSet, webPortSet, otelEnabledSet, otelEndpointSet, otelIntervalSet bool
	fs.Visit(func(f *flag.Flag) {
		switch f.Name {
		case "web-addr":
			webAddrSet = true
		case "web-port":
			webPortSet = true
		case "otel-enabled":
			otelEnabledSet = true
		case "otel-endpoint":
			otelEndpointSet = true
		case "otel-interval":
			otelIntervalSet = true
		}
	})

	if *debugScanFlag {
		return runDebugScan()
	}
	if *debugHRFlag {
		return runDebugHR()
	}

	if *headlessFlag {
		logging.EnableStderr(slog.LevelInfo)
	}

	cfgPath := *cfgPathFlag
	if cfgPath == "" {
		p, err := config.DefaultPath()
		if err != nil {
			return err
		}
		cfgPath = p
	}

	cfg, err := config.Load(cfgPath)
	if err != nil {
		return err
	}
	if otelEnabledSet {
		cfg.OTELEnabled = *otelEnabledFlag
	}
	if otelEndpointSet {
		cfg.OTELEndpoint = *otelEndpointFlag
	}
	if otelIntervalSet && *otelIntervalFlag > 0 {
		cfg.OTELIntervalSeconds = *otelIntervalFlag
	}

	workoutsDir, err := config.ResolveWorkoutsDir(cfg)
	if err != nil {
		return err
	}
	workoutStore := workout.NewStore(workoutsDir)
	workoutRec := workout.NewRecorder(workoutStore)
	statePath := state.DefaultPath(workoutsDir)
	runtimeState, stateExists := app.LoadAndNormalizeRuntimeState(statePath, workoutStore, cfg.RecoveryWindow())

	webAddr, err := resolveWebAddr(cfg.WebPort, *webAddrFlag, webAddrSet, *webPortFlag, webPortSet)
	if err != nil {
		return err
	}

	ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer cancel()
	defer func() {
		if ctx.Err() != nil {
			_ = workoutRec.Detach()
			return
		}
		_ = workoutRec.Close()
	}()

	var bridge *web.Bridge
	telMgr := telemetry.NewManager(telemetry.Config{
		Endpoint:        cfg.OTELEndpoint,
		Token:           cfg.OTELToken,
		IntervalSeconds: cfg.OTELIntervalSeconds,
		ServiceVersion:  version.String(),
	}, func() telemetry.LoopState {
		if bridge == nil {
			return telemetry.LoopState{}
		}
		st := bridge.Snapshot()
		return telemetry.LoopState{
			Running:      st.Running,
			Mode:         st.Mode,
			BPM:          st.BPM,
			EffectiveBPM: st.EffectiveBPM,
			WindowCount:  st.WindowCount,
			HRConnected:  st.HRConnected,
			TargetSpeed:  st.TargetSpeed,
			AppliedSpeed: st.AppliedSpeed,
		}
	})
	defer func() {
		shutCtx, shutCancel := context.WithTimeout(context.Background(), 3*time.Second)
		defer shutCancel()
		_ = telMgr.Shutdown(shutCtx)
	}()
	if cfg.OTELEnabled {
		if err := telMgr.Enable(ctx); err != nil {
			fmt.Fprintf(os.Stderr, "opendraft: otel enable failed: %v\n", err)
		}
	}

	var hrSource domain.HeartRateSource
	var trainerSource domain.TrainerSource
	var fanDisc domain.FanDiscoverer
	var fanFactory tui.FanFactory

	if *mockFlag {
		hrSource = &mockHRSource{}
		trainerSource = &mockTrainerSource{}
		fanDisc = &mockFanDiscoverer{}
		fanFactory = func(dev domain.FanDevice) domain.FanController {
			return &mockFanController{dev: dev}
		}
	} else {
		bleSrc := ble.NewSource().WithTelemetry(telMgr)
		antRadio := ant.NewRadio()
		hrSource = multi.New(
			multi.NamedSource{Name: "ble", Source: bleSrc},
			multi.NamedSource{Name: "ant", Source: antRadio.HRSource()},
		)
		trainerSource = antRadio.TrainerSource()
		defer func() { _ = hrSource.Close() }()
		defer func() { _ = antRadio.Close() }()
		fanDisc = shelly.NewDiscoverer()
		fanFactory = func(dev domain.FanDevice) domain.FanController {
			return shelly.NewClient(dev).WithTelemetry(telMgr)
		}
	}

	var webURL string
	if webAddr != "" || *headlessFlag {
		bridge = web.NewBridge(ctx, nil, cfgPath, cfg)
		bridge.SetTelemetry(telMgr)
		bridge.SetWorkout(workoutStore, workoutRec)
		bridge.SetStatePath(statePath)
		bridge.SetHardware(hrSource, fanDisc, func(dev domain.FanDevice) domain.FanController {
			return fanFactory(dev)
		})
		bridge.SetTrainerSource(trainerSource)
		if webAddr != "" {
			boundAddr, _, err := web.StartServer(ctx, webAddr, bridge)
			if err != nil {
				if errors.Is(err, syscall.EADDRINUSE) {
					return fmt.Errorf("webui port already in use (%s): %w", webAddr, err)
				}
				return fmt.Errorf("start web server (%s): %w", webAddr, err)
			}
			webURL = formatWebURL(boundAddr)
			if *headlessFlag {
				fmt.Printf("opendraft WebUI listening on %s\n", webURL)
			}
		}
	}

	if *headlessFlag {
		if cfg.TrainerDeviceID != "" && bridge != nil {
			if _, err := bridge.ConnectTrainer(cfg.TrainerDeviceID); err != nil {
				fmt.Fprintf(os.Stderr, "opendraft: trainer connect failed: %v\n", err)
			}
		}
		return app.RunHeadless(ctx, app.HeadlessOptions{
			HRSource:        hrSource,
			FanDiscoverer:   fanDisc,
			FanFactory:      fanFactory,
			Config:          cfg,
			UseMock:         *mockFlag,
			Bridge:          bridge,
			Telemetry:       telMgr,
			WorkoutRecorder: workoutRec,
			RuntimeState:    runtimeState,
			StateExists:     stateExists,
		})
	}

	m := tui.NewModel(ctx, hrSource, fanDisc, fanFactory, cfgPath, cfg).
		WithWebBridge(bridge).
		WithWebURL(webURL).
		WithTelemetry(telMgr).
		WithWorkoutRecorder(workoutRec).
		WithStatePath(statePath)
	if stateExists {
		m = m.WithRestoredRuntimeState(runtimeState, cfg.RecoveryWindow())
	}
	p := tea.NewProgram(m, tea.WithAltScreen(), tea.WithMouseCellMotion(), tea.WithContext(ctx))
	if bridge != nil {
		bridge.SetOnDeviceSync(func(hr *domain.HRDevice, fan *domain.FanDevice, c config.Config, fanCtrl domain.FanController) {
			p.Send(tui.WebDeviceSyncMsg{
				HR:      hr,
				Fan:     fan,
				Cfg:     c,
				FanCtrl: fanCtrl,
			})
		})
	}
	if _, err := p.Run(); err != nil {
		return fmt.Errorf("run TUI: %w", err)
	}
	return nil
}

func resolveWebAddr(cfgWebPort int, webAddr string, webAddrSet bool, webPort int, webPortSet bool) (string, error) {
	if webPortSet {
		if webPort < 0 || webPort > 65535 {
			return "", fmt.Errorf("invalid --web-port %d: must be 0..65535", webPort)
		}
		if webPort == 0 {
			return "", nil
		}
		if webAddrSet {
			if webAddr == "" {
				return "", nil
			}
			host, _, err := net.SplitHostPort(webAddr)
			if err != nil {
				return "", fmt.Errorf("invalid --web-addr %q: %w", webAddr, err)
			}
			return net.JoinHostPort(host, strconv.Itoa(webPort)), nil
		}
		return ":" + strconv.Itoa(webPort), nil
	}
	if webAddrSet {
		return webAddr, nil
	}
	if cfgWebPort < 0 || cfgWebPort > 65535 {
		return "", fmt.Errorf("invalid config web_port %d: must be 0..65535", cfgWebPort)
	}
	if cfgWebPort == 0 {
		return "", nil
	}
	return ":" + strconv.Itoa(cfgWebPort), nil
}

func formatWebURL(addr string) string {
	return formatWebURLWithIP(addr, localIPv4)
}

func formatWebURLWithIP(addr string, resolveIP func() string) string {
	host, port, err := net.SplitHostPort(addr)
	if err != nil {
		return "http://" + addr
	}
	if host == "" || host == "0.0.0.0" || host == "::" {
		if ip := resolveIP(); ip != "" {
			host = ip
		} else {
			host = "127.0.0.1"
		}
	}
	return "http://" + net.JoinHostPort(host, port)
}

func localIPv4() string {
	ifaces, err := net.Interfaces()
	if err != nil {
		return ""
	}
	var fallback string
	for _, iface := range ifaces {
		if iface.Flags&net.FlagUp == 0 || iface.Flags&net.FlagLoopback != 0 {
			continue
		}
		addrs, err := iface.Addrs()
		if err != nil {
			continue
		}
		for _, a := range addrs {
			ipNet, ok := a.(*net.IPNet)
			if !ok {
				continue
			}
			ip4 := ipNet.IP.To4()
			if ip4 == nil || ip4.IsLoopback() || ip4.IsLinkLocalUnicast() {
				continue
			}
			if ip4.IsPrivate() {
				return ip4.String()
			}
			if fallback == "" {
				fallback = ip4.String()
			}
		}
	}
	return fallback
}
