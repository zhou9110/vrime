package main

import (
	"fmt"
	"net"
	"os"
	"sort"
	"strings"
)

// bannerInfo is everything the startup message needs.
type bannerInfo struct {
	httpPort  int
	httpsPort int // 0 when HTTPS is not served
	local     bool
	lan       []lanAddr
	certDir   string
	showQR    bool
}

// hostPort returns host, or host:port unless port is the default for http.
func hostPort(host string, port int) string {
	if port == 80 {
		return host
	}
	return fmt.Sprintf("%s:%d", host, port)
}

// privateRank orders addresses by how likely they are the one other devices on
// the same Wi-Fi can reach: home / office ranges first, then everything else
// (VPN and carrier-grade NAT addresses such as Tailscale's 100.64.0.0/10).
func privateRank(ip net.IP) int {
	for i, cidr := range []string{"192.168.0.0/16", "10.0.0.0/8", "172.16.0.0/12"} {
		if _, n, _ := net.ParseCIDR(cidr); n.Contains(ip) {
			return i
		}
	}
	return 3
}

// primaryLAN picks the address to show prominently (and to put in the QR
// code); the rest are listed as alternatives.
func primaryLAN(lan []lanAddr) (lanAddr, []lanAddr) {
	sorted := append([]lanAddr(nil), lan...)
	sort.SliceStable(sorted, func(i, j int) bool { return privateRank(sorted[i].ip) < privateRank(sorted[j].ip) })
	return sorted[0], sorted[1:]
}

func printBanner(b bannerInfo) {
	var out strings.Builder
	p := func(format string, args ...any) { fmt.Fprintf(&out, format+"\n", args...) }

	p("")
	p("VRIME %s 已启动", version)
	p("")
	p("  本机访问    %s", originURL("http", "127.0.0.1", b.httpPort))

	switch {
	case b.local:
		p("")
		p("  其他设备    未开启（使用了 -local，只允许本机访问）")
	case len(b.lan) == 0:
		p("")
		p("  其他设备    没有找到局域网地址，请确认已连接 Wi-Fi 或网线")
	default:
		primary, others := primaryLAN(b.lan)
		p("")
		p("  同一 Wi-Fi / 局域网下的其他设备（手机、平板、头显）：")
		p("")
		p("    在浏览器里输入    %s", hostPort(primary.ip.String(), b.httpPort))
		if b.showQR {
			target := originURL("http", primary.ip.String(), b.httpPort)
			if b.httpsPort != 0 {
				target = originURL("https", primary.ip.String(), b.httpsPort)
			}
			if qrText, err := renderQR(target, "    "); err == nil {
				p("    或用相机扫描二维码：")
				p("")
				out.WriteString(qrText)
			}
		}
		if len(others) > 0 {
			p("")
			var list []string
			for _, a := range others {
				list = append(list, fmt.Sprintf("%s（%s）", hostPort(a.ip.String(), b.httpPort), a.iface))
			}
			p("    其他可用地址      %s", strings.Join(list, "、"))
		}
		p("")
		if b.httpsPort != 0 {
			p("  证书：其他设备会被自动跳转到 HTTPS。首次访问浏览器会提示“证书不受信任”，")
			p("        点「高级 → 仍然访问」即可使用（打字、复制粘贴都可以）。")
			p("        想完全受信任（安装为应用、离线使用），请在设备上打开下面的地址安装一次证书：")
			p("        %s", originURL("http", primary.ip.String(), b.httpPort)+strings.TrimPrefix(caPath, "/"))
			if b.certDir != "" {
				p("        证书文件保存在 %s", b.certDir)
			}
		} else {
			p("  未启用 HTTPS：其他设备可以打字，但无法使用语音输入和安装应用。")
		}
		p("")
		p("  连不上？请确认设备和这台电脑在同一网络，并在系统防火墙提示中允许 VRIME 接收连接。")
	}
	p("")
	p("关闭本窗口或按 Ctrl+C 退出。")
	p("")
	fmt.Print(out.String())
}

// isTerminal reports whether f is an interactive terminal (not a pipe or file).
func isTerminal(f *os.File) bool {
	info, err := f.Stat()
	return err == nil && info.Mode()&os.ModeCharDevice != 0 && os.Getenv("TERM") != "dumb"
}
