// Command loadgen sends requests to gateway at a fixed rate and reports what
// came back.
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"
)

func main() {
	cfg, err := parseFlags(os.Args[1:], os.Stderr)
	if errors.Is(err, flag.ErrHelp) {
		return
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "loadgen:", err)
		os.Exit(2)
	}
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	fmt.Printf("sending %g requests/s to %s for %s\n\n", cfg.rps, cfg.url, cfg.duration)
	fmt.Print(run(ctx, cfg, newClient(cfg.maxOpen)))
}

type config struct {
	url                 string
	rps                 float64
	duration            time.Duration
	errorRate, slowRate float64
	maxOpen             int
}

func parseFlags(args []string, output io.Writer) (config, error) {
	var c config
	f := flag.NewFlagSet("loadgen", flag.ContinueOnError)
	f.SetOutput(output)
	f.StringVar(&c.url, "url", "http://localhost:8081/orders", "address to send POST requests to")
	f.Float64Var(&c.rps, "rps", 50, "requests per second")
	f.DurationVar(&c.duration, "duration", time.Minute, "how long to send")
	f.Float64Var(&c.errorRate, "error-rate", 0, "share of requests that should fail, 0 to 1 (services need ALLOW_FAULTS=1)")
	f.Float64Var(&c.slowRate, "slow-rate", 0, "share of requests that should be slow, 0 to 1 (services need ALLOW_FAULTS=1)")
	// Open requests = rate x response time. gateway answers within 3s, so even
	// if every request took that long, 1000 is enough for 333 requests/s.
	f.IntVar(&c.maxOpen, "max-open", 1000, "most requests that may wait for an answer at once")
	if err := f.Parse(args); err != nil {
		return c, err
	}
	// The conditions are written so that NaN fails them too.
	switch {
	case !(c.rps > 0 && c.rps <= 100_000):
		return c, errors.New("-rps must be above 0 and at most 100000")
	case c.duration <= 0:
		return c, errors.New("-duration must be above 0")
	case !(c.errorRate >= 0 && c.slowRate >= 0 && c.errorRate+c.slowRate <= 1):
		return c, errors.New("-error-rate and -slow-rate must be 0 or more, and together at most 1")
	case c.maxOpen < 1:
		return c, errors.New("-max-open must be at least 1")
	}
	return c, nil
}

// newClient returns a client that can keep maxOpen connections for reuse. The
// default keeps 2 per host, so under load it would open a new connection for
// almost every request, and we would measure that instead of the services.
func newClient(maxOpen int) *http.Client {
	t := http.DefaultTransport.(*http.Transport).Clone()
	t.MaxIdleConns = maxOpen
	t.MaxIdleConnsPerHost = maxOpen
	// Longer than gateway's own limit of 3s, so that we see its 504.
	return &http.Client{Transport: t, Timeout: 5 * time.Second}
}
