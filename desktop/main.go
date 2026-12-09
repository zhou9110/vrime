// VRIME desktop launcher.
//
// A single-file static server: the built web app (dist/) is embedded as a zip
// archive, served on the local network, and opened in the default browser.
//
// This computer opens the app through 127.0.0.1, which browsers treat as a
// secure context, so PWA install, service worker and the microphone (voice
// input) work there without HTTPS. Other devices can use plain HTTP (typing
// works, voice input and PWA install do not) or HTTPS with a local CA, see
// certs.go.
package main

import (
	"archive/zip"
	"bytes"
	_ "embed"
	"flag"
	"fmt"
	"io"
	"log"
	"mime"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path"
	"runtime"
	"strings"
	"time"
)

//go:embed assets.zip
var assets []byte

var version = "dev"

// Default ports are short and easy to type (e.g. in a headset). If they cannot
// be bound (they are below 1024, which needs extra privileges on Linux, or
// another program uses them) we fall back to the alternatives. The result is
// stable on a given computer, which matters because browser storage (settings,
// user dictionary) is per origin, port included.
var (
	httpPorts  = []int{788, 8080}
	httpsPorts = []int{789, 8443}
)

// Where other devices download the local CA certificate.
const caPath = "/vrime-ca.crt"

const marker = "X-Vrime"

func main() {
	port := flag.Int("port", 0, "HTTP port (default: 788, or 8080 if 788 is unavailable)")
	httpsPort := flag.Int("https-port", 0, "HTTPS port (default: 789, or 8443 if 789 is unavailable)")
	noHTTPS := flag.Bool("no-https", false, "do not serve HTTPS")
	local := flag.Bool("local", false, "only accept connections from this computer (127.0.0.1)")
	noQR := flag.Bool("no-qr", false, "do not print the QR code")
	noOpen := flag.Bool("no-open", false, "do not open the browser automatically")
	showVersion := flag.Bool("version", false, "print version and exit")
	flag.Parse()

	colourOK := setupConsole()

	if *showVersion {
		fmt.Println("vrime", version)
		return
	}

	// Do not trust the OS registry (Windows) for these: a wrong .js or .wasm
	// type stops the app from loading.
	for ext, typ := range map[string]string{
		".html":        "text/html; charset=utf-8",
		".js":          "text/javascript; charset=utf-8",
		".css":         "text/css; charset=utf-8",
		".json":        "application/json",
		".webmanifest": "application/manifest+json",
		".wasm":        "application/wasm",
		".data":        "application/octet-stream",
		".svg":         "image/svg+xml",
		".md":          "text/markdown; charset=utf-8",
		".yaml":        "text/plain; charset=utf-8",
	} {
		_ = mime.AddExtensionType(ext, typ)
	}

	zr, err := zip.NewReader(bytes.NewReader(assets), int64(len(assets)))
	if err != nil {
		fatal("embedded assets are corrupted: %v", err)
	}
	files := make(map[string]*zip.File, len(zr.File))
	for _, f := range zr.File {
		if !f.FileInfo().IsDir() {
			files[f.Name] = f
		}
	}

	host := "0.0.0.0"
	if *local {
		host = "127.0.0.1"
	}
	candidates := httpPorts
	if *port != 0 {
		candidates = []int{*port}
	}
	var ln net.Listener
	for _, p := range candidates {
		l, err := net.Listen("tcp4", fmt.Sprintf("%s:%d", host, p))
		if err == nil {
			ln = l
			if p != candidates[0] {
				fmt.Fprintf(os.Stderr, "note: port %d is not available (in use, or it needs extra privileges on Linux), using %d.\n", candidates[0], p)
			}
			break
		}
		// Most likely a second launch: reuse the running instance.
		if isVrime(fmt.Sprintf("127.0.0.1:%d", p)) {
			url := originURL("http", "127.0.0.1", p)
			fmt.Println("VRIME is already running at", url)
			if !*noOpen {
				openBrowser(url)
			}
			return
		}
	}
	if ln == nil {
		fmt.Fprintf(os.Stderr, "ports %v are unavailable, using a random port.\n", candidates)
		fmt.Fprintln(os.Stderr, "note: browser data such as settings is stored per address, so it will not carry over.")
		var err error
		if ln, err = net.Listen("tcp4", host+":0"); err != nil {
			fatal("cannot listen: %v", err)
		}
	}
	actualPort := ln.Addr().(*net.TCPAddr).Port
	url := originURL("http", "127.0.0.1", actualPort)

	lan := lanAddrs()

	// HTTPS is optional: if anything fails, plain HTTP keeps working.
	var certs *certSet
	var tlsLn net.Listener
	if !*local && !*noHTTPS && len(lan) > 0 {
		ips := make([]net.IP, 0, len(lan))
		for _, a := range lan {
			ips = append(ips, a.ip)
		}
		var err error
		if certs, err = loadCerts(ips); err != nil {
			fmt.Fprintf(os.Stderr, "HTTPS disabled: cannot prepare certificates: %v\n", err)
		} else {
			tlsCandidates := httpsPorts
			if *httpsPort != 0 {
				tlsCandidates = []int{*httpsPort}
			}
			for _, p := range tlsCandidates {
				if tlsLn, err = net.Listen("tcp4", fmt.Sprintf("0.0.0.0:%d", p)); err == nil {
					break
				}
			}
			if tlsLn == nil {
				fmt.Fprintf(os.Stderr, "HTTPS disabled: cannot listen on port(s) %v: %v\n", tlsCandidates, err)
				certs = nil
			}
		}
	}

	httpsActual := 0
	if certs != nil {
		httpsActual = tlsLn.Addr().(*net.TCPAddr).Port
	}
	printBanner(bannerInfo{
		httpPort:  actualPort,
		httpsPort: httpsActual,
		local:     *local,
		lan:       lan,
		certDir:   certDirOf(certs),
		showQR:    !*noQR && colourOK && isTerminal(os.Stdout),
	})
	if !*noOpen {
		go func() {
			time.Sleep(300 * time.Millisecond)
			openBrowser(url)
		}()
	}

	h := handler(files, certsPEM(certs))
	httpHandler := h
	if certs != nil {
		httpHandler = redirectToHTTPS(h, tlsLn.Addr().(*net.TCPAddr).Port)
		tlsSrv := &http.Server{
			Handler:           h,
			TLSConfig:         certs.config,
			ReadHeaderTimeout: 10 * time.Second,
			// Browsers that do not trust the certificate yet abort handshakes; keep that quiet.
			ErrorLog: log.New(io.Discard, "", 0),
		}
		go func() { _ = tlsSrv.ServeTLS(tlsLn, "", "") }()
	}
	srv := &http.Server{
		Handler:           httpHandler,
		ReadHeaderTimeout: 10 * time.Second,
	}
	fatal("%v", srv.Serve(ln))
}

// originURL builds scheme://host[:port]/ and leaves out the scheme's default port.
func originURL(scheme, host string, port int) string {
	if (scheme == "http" && port == 80) || (scheme == "https" && port == 443) {
		return fmt.Sprintf("%s://%s/", scheme, host)
	}
	return fmt.Sprintf("%s://%s:%d/", scheme, host, port)
}

// redirectToHTTPS sends other devices to HTTPS so that typing only the address
// in a browser is enough. This computer (loopback is already a secure context)
// and the CA download (needed before HTTPS can be trusted) are left alone.
// The redirect is temporary (302) so browsers never cache it.
func redirectToHTTPS(next http.Handler, httpsPort int) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		host := r.Host
		if h, _, err := net.SplitHostPort(r.Host); err == nil {
			host = h
		}
		loopback := host == "localhost" || (net.ParseIP(host) != nil && net.ParseIP(host).IsLoopback())
		if loopback || r.URL.Path == caPath || (r.Method != http.MethodGet && r.Method != http.MethodHead) {
			next.ServeHTTP(w, r)
			return
		}
		target := strings.TrimSuffix(originURL("https", host, httpsPort), "/") + r.URL.RequestURI()
		http.Redirect(w, r, target, http.StatusFound)
	})
}

func certDirOf(c *certSet) string {
	if c == nil {
		return ""
	}
	return c.dir
}

func certsPEM(c *certSet) []byte {
	if c == nil {
		return nil
	}
	return c.caPEM
}

func handler(files map[string]*zip.File, ca []byte) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set(marker, version)
		if r.Method != http.MethodGet && r.Method != http.MethodHead {
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		if r.URL.Path == caPath && ca != nil {
			w.Header().Set("Content-Type", "application/x-x509-ca-cert")
			w.Header().Set("Content-Disposition", `attachment; filename="vrime-ca.crt"`)
			_, _ = w.Write(ca)
			return
		}
		name := strings.TrimPrefix(path.Clean("/"+r.URL.Path), "/")
		if name == "" {
			name = "index.html"
		}
		f, ok := files[name]
		if !ok {
			http.NotFound(w, r)
			return
		}
		// Large entries (the ~200MB speech model) are stored uncompressed by
		// tools/pack, so they can be served straight out of the embedded
		// archive: no copy in memory, Content-Length and Range work.
		if f.Method == zip.Store {
			if off, err := f.DataOffset(); err == nil {
				w.Header().Set("Cache-Control", "no-cache")
				http.ServeContent(w, r, name, f.Modified, bytes.NewReader(assets[off:off+int64(f.UncompressedSize64)]))
				return
			}
		}
		rc, err := f.Open()
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		defer rc.Close()
		data, err := io.ReadAll(rc)
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		// Local server: always revalidate, the service worker does the caching.
		w.Header().Set("Cache-Control", "no-cache")
		http.ServeContent(w, r, name, f.Modified, bytes.NewReader(data))
	})
}

func isVrime(addr string) bool {
	client := http.Client{Timeout: 2 * time.Second}
	resp, err := client.Head("http://" + addr + "/")
	if err != nil {
		return false
	}
	defer resp.Body.Close()
	return resp.Header.Get(marker) != ""
}

type lanAddr struct {
	ip    net.IP
	iface string
}

// lanAddrs lists the IPv4 addresses other devices can use to reach this computer.
func lanAddrs() []lanAddr {
	ifaces, err := net.Interfaces()
	if err != nil {
		return nil
	}
	var out []lanAddr
	for _, iface := range ifaces {
		if iface.Flags&net.FlagUp == 0 || iface.Flags&net.FlagLoopback != 0 {
			continue
		}
		addrs, err := iface.Addrs()
		if err != nil {
			continue
		}
		for _, a := range addrs {
			ipnet, ok := a.(*net.IPNet)
			if !ok {
				continue
			}
			ip := ipnet.IP.To4()
			if ip == nil || ip.IsLinkLocalUnicast() {
				continue
			}
			out = append(out, lanAddr{ip: ip, iface: iface.Name})
		}
	}
	return out
}

func openBrowser(url string) {
	var cmd *exec.Cmd
	switch runtime.GOOS {
	case "darwin":
		cmd = exec.Command("open", url)
	case "windows":
		cmd = exec.Command("rundll32", "url.dll,FileProtocolHandler", url)
	default:
		cmd = exec.Command("xdg-open", url)
	}
	if err := cmd.Start(); err != nil {
		fmt.Printf("Could not open the browser automatically, please visit %s\n", url)
		return
	}
	go func() { _ = cmd.Wait() }()
}

func fatal(format string, args ...any) {
	fmt.Fprintf(os.Stderr, "vrime: "+format+"\n", args...)
	os.Exit(1)
}
