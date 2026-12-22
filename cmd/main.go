package main

import (
	"flag"
	"os"

	batchv1 "k8s.io/api/batch/v1"
	corev1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/runtime"
	utilruntime "k8s.io/apimachinery/pkg/util/runtime"
	"k8s.io/client-go/kubernetes"
	clientgoscheme "k8s.io/client-go/kubernetes/scheme"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/healthz"
	"sigs.k8s.io/controller-runtime/pkg/log/zap"
	metricsserver "sigs.k8s.io/controller-runtime/pkg/metrics/server"

	pcapv1alpha1 "github.com/pcap-lab/pcap-operator/api/v1alpha1"
	"github.com/pcap-lab/pcap-operator/internal/apiserver"
	"github.com/pcap-lab/pcap-operator/internal/artifacts"
	"github.com/pcap-lab/pcap-operator/internal/controller"
)

var scheme = runtime.NewScheme()

func init() {
	utilruntime.Must(clientgoscheme.AddToScheme(scheme))
	utilruntime.Must(pcapv1alpha1.AddToScheme(scheme))
	utilruntime.Must(batchv1.AddToScheme(scheme))
	utilruntime.Must(corev1.AddToScheme(scheme))
}

func main() {
	var (
		metricsAddr          string
		probeAddr            string
		enableLeaderElection bool
		captureImage         string
		downloadBaseURL      string
		apiAddr              string
		artifactsDir         string
		uiDir                string
	)

	flag.StringVar(&metricsAddr, "metrics-bind-address", ":8080", "metrics bind address")
	flag.StringVar(&probeAddr, "health-probe-bind-address", ":8081", "health probe bind address")
	flag.BoolVar(&enableLeaderElection, "leader-elect", false, "enable leader election")
	flag.StringVar(&captureImage, "capture-image", envOr("PCAP_CAPTURE_IMAGE", "image-registry.openshift-image-registry.svc:5000/pcap-system/pcap-capture:latest"), "tcpdump capture image")
	flag.StringVar(&downloadBaseURL, "download-base-url", envOr("PCAP_DOWNLOAD_BASE_URL", ""), "public base URL for download links")
	flag.StringVar(&apiAddr, "api-bind-address", ":8443", "dashboard/API listen address")
	flag.StringVar(&artifactsDir, "artifacts-dir", envOr("PCAP_ARTIFACTS_DIR", "/artifacts"), "directory where pcap files are stored")
	flag.StringVar(&uiDir, "ui-dir", envOr("PCAP_UI_DIR", "/ui"), "static UI assets directory")
	opts := zap.Options{Development: true}
	opts.BindFlags(flag.CommandLine)
	flag.Parse()

	ctrl.SetLogger(zap.New(zap.UseFlagOptions(&opts)))
	setupLog := ctrl.Log.WithName("setup")

	mgr, err := ctrl.NewManager(ctrl.GetConfigOrDie(), ctrl.Options{
		Scheme:                 scheme,
		Metrics:                metricsserver.Options{BindAddress: metricsAddr},
		HealthProbeBindAddress: probeAddr,
		LeaderElection:         enableLeaderElection,
		LeaderElectionID:       "pcap-operator.pcap.io",
	})
	if err != nil {
		setupLog.Error(err, "unable to start manager")
		os.Exit(1)
	}

	if err = (&controller.PacketCaptureReconciler{
		Client:          mgr.GetClient(),
		Scheme:          mgr.GetScheme(),
		CaptureImage:    captureImage,
		DownloadBaseURL: downloadBaseURL,
	}).SetupWithManager(mgr); err != nil {
		setupLog.Error(err, "unable to create controller", "controller", "PacketCapture")
		os.Exit(1)
	}

	kube, err := kubernetes.NewForConfig(mgr.GetConfig())
	if err != nil {
		setupLog.Error(err, "unable to create kubernetes clientset")
		os.Exit(1)
	}

	artCfg := artifacts.LoadConfigFromEnv()
	if err := artCfg.Validate(); err != nil {
		setupLog.Error(err, "artifact storage/export config invalid")
		os.Exit(1)
	}
	exporter, err := artifacts.NewExporter(artCfg)
	if err != nil {
		setupLog.Error(err, "unable to configure artifact exporter")
		os.Exit(1)
	}
	setupLog.Info("artifact storage",
		"backend", artCfg.Backend,
		"pvc", artCfg.PVCName,
		"dir", artifactsDir,
		"export", artCfg.Export,
	)

	api := &apiserver.Server{
		Client:            mgr.GetClient(),
		Kube:              kube,
		ArtifactsDir:      artifactsDir,
		UIDir:             uiDir,
		Addr:              apiAddr,
		CaptureImage:      captureImage,
		OperatorNamespace: envOr("POD_NAMESPACE", "pcap-system"),
		ArtifactPVCName:   artCfg.PVCName,
		Exporter:          exporter,
	}
	if err := mgr.Add(api); err != nil {
		setupLog.Error(err, "unable to add API server")
		os.Exit(1)
	}

	if err := mgr.AddHealthzCheck("healthz", healthz.Ping); err != nil {
		setupLog.Error(err, "unable to set up health check")
		os.Exit(1)
	}
	if err := mgr.AddReadyzCheck("readyz", healthz.Ping); err != nil {
		setupLog.Error(err, "unable to set up ready check")
		os.Exit(1)
	}

	setupLog.Info("starting manager")
	if err := mgr.Start(ctrl.SetupSignalHandler()); err != nil {
		setupLog.Error(err, "problem running manager")
		os.Exit(1)
	}
}

func envOr(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}
