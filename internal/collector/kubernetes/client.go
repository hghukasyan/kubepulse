package kubernetes

import (
	"fmt"
	"os"
	"path/filepath"
	"time"

	"k8s.io/client-go/kubernetes"
	"k8s.io/client-go/rest"
	"k8s.io/client-go/tools/clientcmd"
	metricsclient "k8s.io/metrics/pkg/client/clientset/versioned"
)

type Clients struct {
	Config     *rest.Config
	Core       kubernetes.Interface
	Metrics    metricsclient.Interface
	Context    string
	Kubeconfig string
}

type Options struct {
	Kubeconfig string
	Context    string
}

func New(opts Options) (*Clients, error) {
	loading := clientcmd.NewDefaultClientConfigLoadingRules()
	if opts.Kubeconfig != "" {
		loading.ExplicitPath = opts.Kubeconfig
	} else if env := os.Getenv("KUBECONFIG"); env != "" {
		loading.ExplicitPath = env
	} else if home, err := os.UserHomeDir(); err == nil {
		loading.Precedence = append([]string{filepath.Join(home, ".kube", "config")}, loading.Precedence...)
	}
	overrides := &clientcmd.ConfigOverrides{}
	if opts.Context != "" {
		overrides.CurrentContext = opts.Context
	}
	cc := clientcmd.NewNonInteractiveDeferredLoadingClientConfig(loading, overrides)
	raw, err := cc.RawConfig()
	if err != nil {
		return nil, fmt.Errorf("load kubeconfig: %w", err)
	}
	ctxName := opts.Context
	if ctxName == "" {
		ctxName = raw.CurrentContext
	}
	cfg, err := cc.ClientConfig()
	if err != nil {
		return nil, fmt.Errorf("build rest config: %w", err)
	}
	cfg.UserAgent = "kubepulse"
	if cfg.QPS == 0 {
		cfg.QPS = 20
	}
	if cfg.Burst == 0 {
		cfg.Burst = 40
	}
	if cfg.Timeout == 0 {
		cfg.Timeout = 15 * time.Second
	}
	if cfg.Insecure {
		return nil, fmt.Errorf("refusing kubeconfig with insecure TLS verification disabled")
	}
	core, err := kubernetes.NewForConfig(cfg)
	if err != nil {
		return nil, err
	}
	mc, err := metricsclient.NewForConfig(cfg)
	if err != nil {
		return nil, err
	}
	return &Clients{
		Config:     cfg,
		Core:       core,
		Metrics:    mc,
		Context:    ctxName,
		Kubeconfig: loading.ExplicitPath,
	}, nil
}
