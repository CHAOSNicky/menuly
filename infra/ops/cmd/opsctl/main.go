// Command opsctl holds the parts of the deploy, rollback and replace-instance
// workflows that run on the GitHub-hosted runner (design §3.8.2, §3.9):
//
//	opsctl probe -url https://app.<domain>/api/ping -out probe.jsonl
//	    Runs the independent probe until SIGTERM or SIGINT. Each SIGUSR1
//	    writes a cutover mark (mark 1, 2, ...).
//	opsctl node-id <task ARN>
//	    Prints the X-Menuly-Node value of a task.
//	opsctl baseline -in probe.jsonl -old <node> [-wait 150s]
//	    Exit 0 once the last 60 s hold only old-node successes.
//	opsctl gate -in probe.jsonl -mode replace|deploy -old <node>[,<node>] -new <node> [-mark 1] [-wait 10m] [-out result.json]
//	    Waits for the decision of design §3.8.2. Exit 0 pass, 1 fail,
//	    2 invalid measurement, 3 no decision before -wait.
//	opsctl node-request -url <URL> -want <node>
//	    One request; exit 0 if it is answered (2xx or 3xx) by that node.
package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	"github.com/chaosnicky/menuly/infra/ops/internal/probe"
)

func main() {
	if len(os.Args) < 2 {
		usage()
	}
	var err error
	code := 0
	switch os.Args[1] {
	case "probe":
		err = runProbe(os.Args[2:])
	case "node-id":
		if len(os.Args) != 3 {
			usage()
		}
		fmt.Println(probe.NodeID(os.Args[2]))
	case "baseline":
		err = runBaseline(os.Args[2:])
	case "gate":
		code, err = runGate(os.Args[2:])
	case "node-request":
		err = runNodeRequest(os.Args[2:])
	default:
		usage()
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "opsctl:", err)
		if code == 0 {
			code = 1
		}
	}
	os.Exit(code)
}

func usage() {
	fmt.Fprintln(os.Stderr, "usage: opsctl probe|node-id|baseline|gate|node-request ... (see the command's doc comment)")
	os.Exit(64)
}

func runProbe(args []string) error {
	fs := flag.NewFlagSet("probe", flag.ExitOnError)
	url := fs.String("url", "", "https://app.<env domain>/api/ping")
	out := fs.String("out", "", "probe log (JSON lines)")
	_ = fs.Parse(args)
	if !strings.HasPrefix(*url, "https://") || *out == "" {
		return errors.New("probe needs -url https://... and -out")
	}
	f, err := os.OpenFile(filepath.Clean(*out), os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o600)
	if err != nil {
		return err
	}
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGTERM, syscall.SIGINT)
	defer stop()
	sig := make(chan os.Signal, 4)
	signal.Notify(sig, syscall.SIGUSR1)
	marks := make(chan string, 4)
	go func() {
		for i := 1; ; i++ {
			select {
			case <-sig:
				marks <- fmt.Sprintf("mark-%d", i)
			case <-ctx.Done():
				return
			}
		}
	}()
	runErr := probe.Run(ctx, probe.Defaults(*url, f), marks)
	if err := f.Close(); runErr == nil {
		runErr = err
	}
	return runErr
}

func readLog(path string) (*probe.Log, error) {
	f, err := os.Open(filepath.Clean(path))
	if err != nil {
		return nil, err
	}
	defer func() { _ = f.Close() }()
	return probe.Parse(f)
}

func runBaseline(args []string) error {
	fs := flag.NewFlagSet("baseline", flag.ExitOnError)
	in := fs.String("in", "", "probe log")
	old := fs.String("old", "", "old node ID(s), comma-separated")
	wait := fs.Duration("wait", 150*time.Second, "how long to wait for a complete baseline")
	_ = fs.Parse(args)
	s := probe.DefaultSpec(probe.ModeReplace, strings.Split(*old, ","), "")
	deadline := time.Now().Add(*wait)
	for {
		l, err := readLog(*in)
		if err != nil {
			return err
		}
		berr := probe.BaselineReady(l, s)
		if berr == nil {
			fmt.Printf("baseline complete at probe time %.3f s\n", l.Now)
			return nil
		}
		if time.Now().After(deadline) {
			return fmt.Errorf("baseline not complete: %w", berr)
		}
		time.Sleep(time.Second)
	}
}

func runGate(args []string) (int, error) {
	fs := flag.NewFlagSet("gate", flag.ExitOnError)
	in := fs.String("in", "", "probe log")
	mode := fs.String("mode", "", "replace or deploy")
	old := fs.String("old", "", "old node ID(s), comma-separated")
	newNode := fs.String("new", "", "new node ID")
	mark := fs.Int("mark", 1, "cutover mark (1-based)")
	wait := fs.Duration("wait", 10*time.Minute, "how long to wait for a decision")
	out := fs.String("out", "", "write the result JSON here as well")
	_ = fs.Parse(args)
	m := probe.Mode(*mode)
	if m != probe.ModeReplace && m != probe.ModeDeploy {
		return 64, errors.New("-mode must be replace or deploy")
	}
	s := probe.DefaultSpec(m, strings.Split(*old, ","), *newNode)
	s.Mark = *mark
	deadline := time.Now().Add(*wait)
	for {
		l, err := readLog(*in)
		if err != nil {
			return 1, err
		}
		r := probe.Evaluate(l, s)
		if r.Decision != probe.Pending || time.Now().After(deadline) {
			b, _ := json.MarshalIndent(r, "", "  ")
			fmt.Println(string(b))
			if *out != "" {
				if err := os.WriteFile(filepath.Clean(*out), b, 0o600); err != nil {
					return 1, err
				}
			}
			switch r.Decision {
			case probe.Pass:
				return 0, nil
			case probe.Fail:
				return 1, errors.New("gate failed: " + r.Reason)
			case probe.Invalid:
				return 2, errors.New("invalid measurement: " + r.Reason)
			default:
				return 3, errors.New("no decision before the wait expired")
			}
		}
		time.Sleep(200 * time.Millisecond)
	}
}

func runNodeRequest(args []string) error {
	fs := flag.NewFlagSet("node-request", flag.ExitOnError)
	url := fs.String("url", "", "URL through CloudFront")
	want := fs.String("want", "", "expected node ID")
	_ = fs.Parse(args)
	c := &http.Client{
		Timeout:       10 * time.Second,
		Transport:     &http.Transport{Proxy: http.ProxyFromEnvironment, DisableKeepAlives: true},
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}
	req, err := http.NewRequestWithContext(context.Background(), http.MethodGet, *url, nil)
	if err != nil {
		return err
	}
	resp, err := c.Do(req)
	if err != nil {
		return err
	}
	if err := resp.Body.Close(); err != nil {
		return err
	}
	got := resp.Header.Get(probe.NodeHeader)
	if resp.StatusCode >= 400 || got != *want {
		return fmt.Errorf("%s: status %d, node %q, want %q", *url, resp.StatusCode, got, *want)
	}
	fmt.Printf("%s answered by %s (status %d)\n", *url, got, resp.StatusCode)
	return nil
}
