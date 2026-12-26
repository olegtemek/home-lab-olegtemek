package main

import (
	"context"
	"crypto/sha256"
	"crypto/subtle"
	"fmt"
	"log"
	"net/http"
	"os"
	"os/exec"
	"regexp"
	"strings"
	"sync"
	"time"
)

const (
	basicUsername = "deploy"
	deployTimeout = 10 * time.Minute
)

var serviceNamePattern = regexp.MustCompile(`^[a-zA-Z0-9._-]+$`)
var hostnameMountPattern = regexp.MustCompile(`/containers/([a-f0-9]{64})/hostname$`)

type deployHandler struct {
	tokenHash [sha256.Size]byte
	services  map[string]struct{}
	project   string
	mu        sync.Mutex
}

func main() {
	token := os.Getenv("DEPLOY_TOKEN")
	if strings.TrimSpace(token) == "" {
		log.Fatal("DEPLOY_TOKEN is required")
	}

	services := make(map[string]struct{})
	for name := range strings.SplitSeq(os.Getenv("DEPLOY_SERVICES"), ",") {
		name = strings.TrimSpace(name)
		if !serviceNamePattern.MatchString(name) {
			log.Fatalf("invalid service name in DEPLOY_SERVICES: %q", name)
		}
		services[name] = struct{}{}
	}

	if _, err := exec.LookPath("docker-compose"); err != nil {
		log.Fatal(err)
	}

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	project, err := ownComposeProject(ctx)
	cancel()
	if err != nil {
		log.Fatal(err)
	}

	handler := &deployHandler{
		tokenHash: sha256.Sum256([]byte(token)),
		services:  services,
		project:   project,
	}
	mux := http.NewServeMux()
	mux.HandleFunc("GET /health", func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
	})
	mux.HandleFunc("POST /deploy/{service_name}", handler.deploy)

	server := &http.Server{
		Addr:              ":8080",
		Handler:           mux,
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       10 * time.Second,
		WriteTimeout:      deployTimeout + 15*time.Second,
		IdleTimeout:       time.Minute,
		MaxHeaderBytes:    16 << 10,
	}
	log.Printf("listening on %s", server.Addr)
	log.Fatal(server.ListenAndServe())
}

func ownComposeProject(ctx context.Context) (string, error) {
	mountInfo, err := os.ReadFile("/proc/self/mountinfo")
	if err != nil {
		return "", fmt.Errorf("read container mounts: %w", err)
	}
	containerID := containerIDFromMounts(string(mountInfo))
	if containerID == "" {
		return "", fmt.Errorf("could not identify this Docker container from its /etc/hostname mount")
	}

	const format = `{{with index .Config.Labels "com.docker.compose.project"}}{{.}}{{end}}`
	command := exec.CommandContext(ctx, "docker", "container", "inspect", "--format", format, containerID)
	command.Stderr = os.Stderr
	output, err := command.Output()
	if err != nil {
		return "", fmt.Errorf("inspect this Docker container: %w", err)
	}
	project := strings.TrimSpace(string(output))
	if project == "" {
		return "", fmt.Errorf("this Docker container has no Compose project label")
	}
	return project, nil
}

func containerIDFromMounts(mountInfo string) string {
	// Docker bind-mounts /etc/hostname from a directory named after the full container ID.
	for line := range strings.SplitSeq(mountInfo, "\n") {
		fields := strings.Fields(line)
		if len(fields) >= 5 && fields[4] == "/etc/hostname" {
			if match := hostnameMountPattern.FindStringSubmatch(fields[3]); match != nil {
				return match[1]
			}
		}
	}
	return ""
}

func (handler *deployHandler) deploy(w http.ResponseWriter, r *http.Request) {
	username, token, ok := r.BasicAuth()
	tokenHash := sha256.Sum256([]byte(token))
	tokenMatches := subtle.ConstantTimeCompare(tokenHash[:], handler.tokenHash[:]) == 1
	if !ok || username != basicUsername || !tokenMatches {
		w.Header().Set("WWW-Authenticate", `Basic realm="service-puller"`)
		http.Error(w, "unauthorized", http.StatusUnauthorized)
		return
	}

	service := r.PathValue("service_name")
	if _, allowed := handler.services[service]; !allowed {
		http.NotFound(w, r)
		return
	}

	if !handler.mu.TryLock() {
		http.Error(w, "a deployment is already running", http.StatusConflict)
		return
	}
	defer handler.mu.Unlock()

	// Let an accepted deploy finish if the client disconnects.
	ctx, cancel := context.WithTimeout(context.WithoutCancel(r.Context()), deployTimeout)
	defer cancel()

	log.Printf("deploying %s", service)
	if !handler.runCompose(w, ctx, "pull", "--policy", "always", "--", service) {
		return
	}
	if !handler.runCompose(w, ctx, "up", "--detach", "--no-deps", "--no-build", "--pull", "never", "--force-recreate", "--wait", "--", service) {
		return
	}

	log.Printf("deployed %s", service)
	w.WriteHeader(http.StatusNoContent)
}

func (handler *deployHandler) runCompose(w http.ResponseWriter, ctx context.Context, args ...string) bool {
	command := exec.CommandContext(ctx, "docker-compose", append([]string{"--project-name=" + handler.project}, args...)...)
	command.Stdout = os.Stdout
	command.Stderr = os.Stderr
	if err := command.Run(); err != nil {
		log.Printf("compose %s failed for %s: %v", args[0], args[len(args)-1], err)
		if ctx.Err() == context.DeadlineExceeded {
			http.Error(w, "deployment timed out", http.StatusGatewayTimeout)
			return false
		}
		http.Error(w, "compose "+args[0]+" failed", http.StatusBadGateway)
		return false
	}
	return true
}
