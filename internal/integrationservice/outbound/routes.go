package outbound

import (
	"bufio"
	"encoding/binary"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net"
	"net/netip"
	"os"
	"strconv"
	"strings"
)

// Đọc card mạng và bảng định tuyến của máy đang chạy, cho EDRNetwork.

const (
	routeFile4 = "/proc/net/route"      // Bảng định tuyến IPv4 của Linux.
	routeFile6 = "/proc/net/ipv6_route" // Bảng IPv6; vắng khi máy tắt IPv6.
	rtfGateway = 0x2                    // Cờ RTF_GATEWAY: tuyến đi qua một gateway.
)

// machineCards trả địa chỉ của máy kèm dải của card mang nó, ví dụ "172.18.0.5/16".
func machineCards() ([]netip.Prefix, error) {
	addresses, err := net.InterfaceAddrs()
	if err != nil {
		return nil, err
	}
	var cards []netip.Prefix
	for _, address := range addresses {
		network, ok := address.(*net.IPNet)
		if !ok {
			continue
		}
		ip, ok := netip.AddrFromSlice(network.IP)
		if !ok {
			continue
		}
		ones, bits := network.Mask.Size()
		if ip.Is4In6() && bits == 128 { // Mặt nạ viết theo 128 bit cho một địa chỉ IPv4.
			ones -= 96
		}
		cards = append(cards, netip.PrefixFrom(ip.Unmap(), ones))
	}
	return cards, nil
}

// machineGateways trả các gateway mặc định, IPv4 và IPv6. Không đọc được bảng IPv4 là
// lỗi: không biết gateway thì không biết hết địa chỉ của máy chủ.
func machineGateways() ([]netip.Addr, error) {
	gateways, err := routesFrom(routeFile4, gateways4)
	if err != nil {
		return nil, err
	}
	gateways6, err := routesFrom(routeFile6, gateways6)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return nil, err
	}
	return append(gateways, gateways6...), nil
}

// routesFrom mở path và đọc nó bằng parse.
func routesFrom(path string, parse func(io.Reader) ([]netip.Addr, error)) ([]netip.Addr, error) {
	file, err := os.Open(path) // #nosec G304 -- path là một trong hai hằng ở trên.
	if err != nil {
		return nil, err
	}
	defer func() { _ = file.Close() }() // Chỉ đọc: lỗi đóng không mất gì.
	gateways, err := parse(file)
	if err != nil {
		return nil, fmt.Errorf("đọc %s: %w", path, err)
	}
	return gateways, nil
}

// gateways4 đọc khuôn của /proc/net/route. Cột: Iface Destination Gateway Flags RefCnt
// Use Metric Mask …; địa chỉ là số 32 bit viết hex theo thứ tự byte của máy. Trả
// gateway của các tuyến mặc định (đích và mặt nạ đều 0).
func gateways4(r io.Reader) ([]netip.Addr, error) {
	var out []netip.Addr
	lines := bufio.NewScanner(r)
	lines.Scan() // Dòng tiêu đề.
	for lines.Scan() {
		fields := strings.Fields(lines.Text())
		if len(fields) < 8 || fields[1] != "00000000" || fields[7] != "00000000" {
			continue
		}
		flags, err := strconv.ParseUint(fields[3], 16, 32)
		if err != nil {
			return nil, fmt.Errorf("cờ của tuyến: %w", err)
		}
		if flags&rtfGateway == 0 {
			continue
		}
		value, err := strconv.ParseUint(fields[2], 16, 32)
		if err != nil {
			return nil, fmt.Errorf("gateway của tuyến: %w", err)
		}
		var ip [4]byte
		binary.NativeEndian.PutUint32(ip[:], uint32(value))
		out = append(out, netip.AddrFrom4(ip))
	}
	return out, lines.Err()
}

// gateways6 đọc khuôn của /proc/net/ipv6_route. Cột: đích, độ dài đích, nguồn, độ dài
// nguồn, chặng kế, metric, refcnt, use, cờ, card; địa chỉ là 32 ký tự hex theo thứ tự
// mạng. Trả chặng kế của các tuyến mặc định.
func gateways6(r io.Reader) ([]netip.Addr, error) {
	var out []netip.Addr
	lines := bufio.NewScanner(r)
	for lines.Scan() {
		fields := strings.Fields(lines.Text())
		if len(fields) < 10 || strings.Trim(fields[0], "0") != "" || fields[1] != "00" {
			continue
		}
		flags, err := strconv.ParseUint(fields[8], 16, 32)
		if err != nil {
			return nil, fmt.Errorf("cờ của tuyến IPv6: %w", err)
		}
		if flags&rtfGateway == 0 {
			continue
		}
		ip, err := hex.DecodeString(fields[4])
		if err != nil || len(ip) != 16 {
			return nil, fmt.Errorf("chặng kế IPv6 %q sai khuôn", fields[4])
		}
		out = append(out, netip.AddrFrom16([16]byte(ip)))
	}
	return out, lines.Err()
}
