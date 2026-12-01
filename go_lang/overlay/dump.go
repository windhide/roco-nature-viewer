// dump.go 调试落盘:原始消息与展示行的二进制/文本双格式记录。
package main

import (
	"encoding/binary"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"sync"
	"time"

	"rocomsniff/internal/opname"
	"rocomsniff/internal/sniff"
)

// captureDumper 记录消息流(可选开启)。
type captureDumper struct {
	mu      sync.Mutex
	dir     string
	txt     *os.File
	bin     *os.File
	rows    *os.File
	id      uint64
}

// startDebugDump 在设置开启时创建落盘目录与文件。
func startDebugDump(st *Settings) *captureDumper {
	if !st.Dump {
		return nil
	}
	dir := filepath.Join(exeDir(), "dump",
		time.Now().Format("20060102-150405"))
	if err := os.MkdirAll(dir, 0o755); err != nil {
		log.Printf("落盘目录创建失败: %v", err)
		return nil
	}
	d := &captureDumper{dir: dir}
	if err := d.writeHeader(); err != nil {
		log.Printf("落盘初始化失败: %v", err)
		return nil
	}
	log.Printf("调试落盘开启: %s", dir)
	return d
}

// writeHeader 写文本头。
func (d *captureDumper) writeHeader() error {
	var err error
	if d.txt, err = os.Create(filepath.Join(d.dir, "capture.txt")); err != nil {
		return err
	}
	if d.rows, err = os.Create(filepath.Join(d.dir, "rows.txt")); err != nil {
		return err
	}
	fmt.Fprintf(d.txt, "# rocom overlay dump %s\n", time.Now().Format(time.RFC3339))
	return d.writeBinHeader()
}

// writeBinHeader 写二进制头(magic + 版本)。
func (d *captureDumper) writeBinHeader() error {
	var err error
	if d.bin, err = os.Create(filepath.Join(d.dir, "capture.bin")); err != nil {
		return err
	}
	var head [8]byte
	copy(head[:], "ROCDUMP1")
	_, err = d.bin.Write(head[:])
	return err
}

// OnMsg 记录一条消息(文本 + 二进制)。
func (d *captureDumper) OnMsg(m *sniff.Msg) {
	if d == nil {
		return
	}
	d.mu.Lock()
	defer d.mu.Unlock()
	d.id++
	ts := m.Time.UnixMilli()
	fmt.Fprintf(d.txt, "%d %s %s body=%d\n",
		d.id, m.Direction, opname.Lookup(m.Opcode), len(m.AppBody))

	var buf []byte
	buf = binary.LittleEndian.AppendUint64(buf, d.id)
	buf = binary.LittleEndian.AppendUint64(buf, uint64(ts))
	buf = binary.LittleEndian.AppendUint16(buf, m.Opcode)
	buf = append(buf, byte(m.Direction))
	buf = binary.LittleEndian.AppendUint32(buf, uint32(len(m.AppBody)))
	buf = append(buf, m.AppBody...)
	if d.bin != nil {
		_, _ = d.bin.Write(buf)
	}
}

// OnRows 记录一次渲染行。
func (d *captureDumper) OnRows(rows []string) {
	if d == nil {
		return
	}
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.rows == nil {
		return
	}
	fmt.Fprintf(d.rows, "---- %s\n", time.Now().Format("15:04:05"))
	for _, r := range rows {
		fmt.Fprintln(d.rows, r)
	}
}

// Close 收尾。
func (d *captureDumper) Close() {
	if d == nil {
		return
	}
	d.mu.Lock()
	defer d.mu.Unlock()
	for _, f := range []*os.File{d.txt, d.bin, d.rows} {
		if f != nil {
			f.Close()
		}
	}
}

// debugLoop 周期性输出统计日志。
func debugLoop(col *sniff.Collector, d *captureDumper, stop <-chan struct{}) {
	t := time.NewTicker(30 * time.Second)
	defer t.Stop()
	for {
		select {
		case <-stop:
			return
		case <-t.C:
			w := col.WorldView()
			log.Printf("消息 %d 密钥 %d 战斗 %d 场景人数 %d",
				w.Stats["msg"], w.Stats["keys"], w.Stats["battle"], w.Home.Count)
			if d != nil {
				var rows []string
				for k, v := range w.Stats {
					rows = append(rows, fmt.Sprintf("%s=%d", k, v))
				}
				d.OnRows(rows)
			}
		}
	}
}
