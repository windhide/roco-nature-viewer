// Package pump 组装实时/离线 gopacket 包源:网卡抓包与 pcap 文件(含多文件轮转)。
package pump

import (
	"fmt"
	"io"
	"os"
	"strings"

	"github.com/google/gopacket"
	"github.com/google/gopacket/layers"
	"github.com/google/gopacket/pcapgo"

	"rocomsniff/internal/npcap"
)

// 游戏服候选端口(历年客户端见过的取值;-port 之外的兜底探测)。
var CandidatePorts = []int{8195, 8006, 8300, 1200, 1250, 1100, 1150, 1050, 1051, 8610, 8606}

// Live 打开指定网卡实时抓包(port 为游戏服端口)。
// device 为空时自动选择第一块非虚拟、有 IPv4 的网卡。
func Live(device string, port int) (*gopacket.PacketSource, io.Closer, error) {
	dev, err := Select(device)
	if err != nil {
		return nil, nil, err
	}
	h, err := npcap.NewHandle(dev.Name, port)
	if err != nil {
		return nil, nil, err
	}
	src := gopacket.NewPacketSource(h, layers.LinkTypeEthernet)
	src.NoCopy = true
	return src, h, nil
}

// Select 按名称选卡;空名走自动选择。
func Select(name string) (*npcap.Device, error) {
	devs, err := npcap.Devices()
	if err != nil {
		return nil, err
	}
	if strings.TrimSpace(name) != "" {
		for i := range devs {
			if devs[i].Name == name || norm(devs[i].Name) == norm(name) {
				return &devs[i], nil
			}
		}
		return nil, fmt.Errorf("pump: 找不到网卡 %q", name)
	}
	return autoSelect(devs)
}

// autoSelect 挑第一块非虚拟且带 IPv4 的网卡。
func autoSelect(devs []npcap.Device) (*npcap.Device, error) {
	for i := range devs {
		d := devs[i]
		if d.IPv4 == "" || d.IsVirtual() {
			continue
		}
		return &devs[i], nil
	}
	return nil, fmt.Errorf("pump: 未找到可用的物理网卡(请用 -device 指定)")
}

// norm 归一化设备名用于比较:去前缀/反斜杠/连字符,转小写。
func norm(s string) string {
	s = strings.TrimPrefix(s, `\Device\NPF_`)
	s = strings.ReplaceAll(s, `\`, "")
	s = strings.ReplaceAll(s, "-", "")
	return strings.ToLower(strings.TrimSpace(s))
}

// multiFile 依序读取多份 pcap 文件,表现为一个连续包源。
type multiFile struct {
	files   []string
	nextIdx int
	cur     *pcapgo.Reader
	cf      *os.File
	link    layers.LinkType
}

// File 离线回放一份或多份 pcap(多份按顺序当一条流,见 capture.RunOfflineFiles)。
func File(paths ...string) (*gopacket.PacketSource, error) {
	if len(paths) == 0 {
		return nil, fmt.Errorf("pump: 未指定 pcap 文件")
	}
	for _, p := range paths {
		if _, err := os.Stat(p); err != nil {
			return nil, fmt.Errorf("pump: %w", err)
		}
	}
	m := &multiFile{files: paths}
	if err := m.open(); err != nil {
		return nil, err
	}
	src := gopacket.NewPacketSource(m, m.link)
	return src, nil
}

// open 切到下一个文件。
func (m *multiFile) open() error {
	if m.cf != nil {
		m.cf.Close()
		m.cf, m.cur = nil, nil
	}
	if m.nextIdx >= len(m.files) {
		return io.EOF
	}
	f, err := os.Open(m.files[m.nextIdx])
	if err != nil {
		return err
	}
	r, err := pcapgo.NewReader(f)
	if err != nil {
		f.Close()
		return err
	}
	m.cf, m.cur, m.link = f, r, r.LinkType()
	m.nextIdx++
	return nil
}

// ReadPacketData 实现 gopacket.PacketDataSource,跨文件连续。
func (m *multiFile) ReadPacketData() ([]byte, gopacket.CaptureInfo, error) {
	for {
		if m.cur == nil {
			if err := m.open(); err != nil {
				return nil, gopacket.CaptureInfo{}, err
			}
		}
		data, ci, err := m.cur.ReadPacketData()
		if err != nil {
			if err := m.open(); err != nil {
				return nil, gopacket.CaptureInfo{}, err
			}
			continue
		}
		return data, ci, nil
	}
}
