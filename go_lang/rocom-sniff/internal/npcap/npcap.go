// Package npcap 通过 LoadLibrary 动态加载 wpcap.dll(Npcap),免 cgo 完成实时抓包。
package npcap

import (
	"fmt"
	"strings"
	"sync"
	"syscall"
	"time"
	"unsafe"

	"github.com/google/gopacket"
)

const errBufSize = 256

var (
	mu       sync.Mutex
	wpcap    *syscall.LazyDLL
	loaded   bool
	loadErr  error
	procFindAllDevs,
	procFreeAllDevs,
	procCreate,
	procSetPromisc,
	procSetTimeout,
	procSetImmediateMode,
	procSetBuffSize,
	procActivate,
	procCompile,
	procSetFilter,
	procNextEx,
	procStats,
	procClose,
	procGetErr,
	procDataLink,
	procDataLinkName,
	procSendPacket uintptr
)

// load 在首次使用时解析 wpcap.dll 导出函数。
func load() error {
	mu.Lock()
	defer mu.Unlock()
	if loaded {
		return loadErr
	}
	loaded = true
	wpcap = syscall.NewLazyDLL("wpcap.dll")
	specs := []struct {
		name string
		pp   *uintptr
	}{
		{"pcap_findalldevs", &procFindAllDevs},
		{"pcap_freealldevs", &procFreeAllDevs},
		{"pcap_create", &procCreate},
		{"pcap_set_promisc", &procSetPromisc},
		{"pcap_set_timeout", &procSetTimeout},
		{"pcap_set_immediate_mode", &procSetImmediateMode},
		{"pcap_set_buffsize", &procSetBuffSize},
		{"pcap_activate", &procActivate},
		{"pcap_compile", &procCompile},
		{"pcap_setfilter", &procSetFilter},
		{"pcap_next_ex", &procNextEx},
		{"pcap_stats", &procStats},
		{"pcap_close", &procClose},
		{"pcap_geterr", &procGetErr},
		{"pcap_datalink", &procDataLink},
		{"pcap_datalink_val_to_name", &procDataLinkName},
	}
	for _, s := range specs {
		p := wpcap.NewProc(s.name)
		if p.Find() != nil {
			loadErr = fmt.Errorf("npcap: %s 不可用(请安装 Npcap)", s.name)
			return loadErr
		}
		*s.pp = p.Addr()
	}
	return nil
}

func call1(addr uintptr, a uintptr) uintptr {
	r, _, _ := syscall.SyscallN(addr, a)
	return r
}

// Device 是一块被抓包程序看到的网卡。
type Device struct {
	Name        string // pcap 设备名,如 \Device\NPF_{GUID}
	Desc        string
	Flags       uint32
	IPv4        string // 首个 IPv4 地址(可能为空)
	IsLoopback  bool
}

// IsVirtual 判断是否虚拟/回环网卡(自动选卡时跳过)。
func (d Device) IsVirtual() bool {
	kw := []string{"virtual", "vmware", "virtualbox", "vbox", "hyper-v", "loopback",
		"tap", "tun", "vpn", "wan miniport", "bluetooth", "microsoft wi-fi direct"}
	return containsFold(d.Desc, kw) || containsFold(d.Name, kw)
}

func containsFold(s string, subs []string) bool {
	ls := strings.ToLower(s)
	for _, sub := range subs {
		if strings.Contains(ls, sub) {
			return true
		}
	}
	return false
}

// Devices 枚举本机全部 pcap 网卡。
func Devices() ([]Device, error) {
	if err := load(); err != nil {
		return nil, err
	}
	var all *rawDevice
	errbuf := make([]byte, errBufSize)
	rc, _, _ := syscall.SyscallN(procFindAllDevs,
		uintptr(unsafe.Pointer(&all)), uintptr(unsafe.Pointer(&errbuf[0])))
	if rc != 0 {
		return nil, fmt.Errorf("npcap: 枚举网卡失败: %s", cstring(&errbuf[0]))
	}
	defer call1(procFreeAllDevs, uintptr(unsafe.Pointer(all)))
	var out []Device
	for d := all; d != nil; d = d.next {
		dev := Device{
			Name:       cstring(d.name),
			Desc:       cstring(d.desc),
			Flags:      d.flags,
			IsLoopback: d.flags&1 != 0,
		}
		dev.IPv4 = firstIPv4(d.addr)
		out = append(out, dev)
	}
	return out, nil
}

// rawDevice 对应 pcap_if_t。
type rawDevice struct {
	next  *rawDevice
	name  *byte
	desc  *byte
	addr  *rawAddr
	flags uint32
	_     uint32
}

// rawAddr 对应 pcap_addr。
type rawAddr struct {
	next                *rawAddr
	addr, netmask       *sockaddr
	broadaddr, dstaddr  *sockaddr
}

// sockaddr_in: family(u16) port(u16) addr(4B)。
type sockaddr struct {
	family uint16
	port   uint16
	ip     [4]byte
	_      [12]byte
}

func firstIPv4(a *rawAddr) string {
	for ; a != nil; a = a.next {
		if a.addr == nil || a.addr.family != 2 { // AF_INET
			continue
		}
		ip := a.addr.ip
		return fmt.Sprintf("%d.%d.%d.%d", ip[0], ip[1], ip[2], ip[3])
	}
	return ""
}

func cstring(p *byte) string {
	if p == nil {
		return ""
	}
	s := unsafe.Slice(p, 256)
	for i, c := range s {
		if c == 0 {
			return string(s[:i])
		}
	}
	return string(s)
}

// Handle 是一个已激活的抓包句柄。
type Handle struct {
	ptr   uintptr
	dev   Device
	expr  string
	link  int
}

func (h *Handle) String() string {
	if h == nil {
		return "<nil>"
	}
	return h.dev.Name
}

// NewHandle 打开网卡并应用 BPF 过滤器 "tcp port <port>"。
func NewHandle(device string, port int) (*Handle, error) {
	devs, err := Devices()
	if err != nil {
		return nil, err
	}
	var dev *Device
	for i := range devs {
		if devs[i].Name == device || normName(devs[i].Name) == normName(device) {
			dev = &devs[i]
			break
		}
	}
	if dev == nil {
		return nil, fmt.Errorf("npcap: 找不到网卡 %q", device)
	}
	return openDevice(*dev, port)
}

func normName(s string) string {
	return strings.ToLower(strings.ReplaceAll(strings.TrimPrefix(s, `\Device\NPF_`), "-", ""))
}

func openDevice(dev Device, port int) (*Handle, error) {
	if err := load(); err != nil {
		return nil, err
	}
	errbuf := make([]byte, errBufSize)
	namep, err := syscall.BytePtrFromString(dev.Name)
	if err != nil {
		return nil, err
	}
	h := call1(procCreate, uintptr(unsafe.Pointer(namep)))
	if h == 0 {
		return nil, fmt.Errorf("npcap: 创建句柄失败")
	}
	handle := &Handle{ptr: h, dev: dev}
	defer func() {
		if handle.ptr == 0 {
			call1(procClose, h)
		}
	}()
	syscall.SyscallN(procSetPromisc, h, 1)
	syscall.SyscallN(procSetTimeout, h, 500)
	syscall.SyscallN(procSetImmediateMode, h, 1)
	syscall.SyscallN(procSetBuffSize, h, 1<<20)
	if rc, _, _ := syscall.SyscallN(procActivate, h); rc != 0 {
		return nil, fmt.Errorf("npcap: 激活失败(rc=%d): %s", rc, handle.errText(errbuf))
	}
	expr := fmt.Sprintf("tcp port %d", port)
	if err := setFilter(handle, expr); err != nil {
		return nil, err
	}
	handle.link = int(call1(procDataLink, h))
	return handle, nil
}

func (h *Handle) errText(errbuf []byte) string {
	syscall.SyscallN(procGetErr, h.ptr, uintptr(unsafe.Pointer(&errbuf[0])))
	return cstring(&errbuf[0])
}

// bpf_program 对应 struct bpf_program。
type bpfProgram struct {
	len   uint32
	_     uint32
	insns *byte
}

func setFilter(h *Handle, expr string) error {
	var pg bpfProgram
	exprp, err := syscall.BytePtrFromString(expr)
	if err != nil {
		return err
	}
	if rc, _, _ := syscall.SyscallN(procCompile, h.ptr,
		uintptr(unsafe.Pointer(&pg)), uintptr(unsafe.Pointer(exprp)), 1, 0xffffffff); rc != 0 {
		errbuf := make([]byte, errBufSize)
		return fmt.Errorf("npcap: BPF 编译失败(%s): %s", expr, h.errText(errbuf))
	}
	if rc, _, _ := syscall.SyscallN(procSetFilter, h.ptr, uintptr(unsafe.Pointer(&pg))); rc != 0 {
		errbuf := make([]byte, errBufSize)
		return fmt.Errorf("npcap: 设置过滤器失败: %s", h.errText(errbuf))
	}
	return nil
}

// LinkName 返回链路层类型名(如 EN10MB)。
func (h *Handle) LinkName() string {
	p := call1(procDataLinkName, uintptr(h.link))
	if p == 0 {
		return ""
	}
	return cstring((*byte)(unsafe.Pointer(p)))
}

// pcap_pkthdr: timeval(2×i64) + caplen + len。
type pktHdr struct {
	sec, usec int64
	caplen    uint32
	length    uint32
}

// ReadPacketData 读取下一个包;超时返回 err 为空。
func (h *Handle) ReadPacketData() ([]byte, gopacket.CaptureInfo, error) {
	var hdr *pktHdr
	var data *byte
	rc, _, _ := syscall.SyscallN(procNextEx, h.ptr,
		uintptr(unsafe.Pointer(&hdr)), uintptr(unsafe.Pointer(&data)))
	switch rc {
	case 1: // 读到包
	case 0: // 超时
		return nil, gopacket.CaptureInfo{}, nil
	default:
		errbuf := make([]byte, errBufSize)
		return nil, gopacket.CaptureInfo{}, fmt.Errorf("npcap: %s", h.errText(errbuf))
	}
	buf := unsafe.Slice(data, hdr.caplen)
	out := make([]byte, hdr.caplen)
	copy(out, buf)
	ci := gopacket.CaptureInfo{
		Timestamp:      time.Unix(hdr.sec, hdr.usec*1000),
		CaptureLength:  int(hdr.caplen),
		Length:         int(hdr.length),
		InterfaceIndex: 0,
	}
	return out, ci, nil
}

// Close 关闭句柄。
func (h *Handle) Close() error {
	mu.Lock()
	defer mu.Unlock()
	if h != nil && h.ptr != 0 {
		call1(procClose, h.ptr)
		h.ptr = 0
	}
	return nil
}
