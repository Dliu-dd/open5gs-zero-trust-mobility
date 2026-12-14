// Single TCP upload to the isolated UPF gateway. Report only bytes read by the receiver.
package main

import (
	"fmt"
	"io"
	"log"
	"net"
	"os"
	"time"
)

const addr = "10.45.0.1:9099"

func main() {
	if len(os.Args) != 2 {
		log.Fatal("expected receive or send")
	}
	switch os.Args[1] {
	case "receive":
		ln, err := net.Listen("tcp4", addr)
		if err != nil {
			log.Fatal(err)
		}
		defer ln.Close()
		c, err := ln.Accept()
		if err != nil {
			log.Fatal(err)
		}
		defer c.Close()
		start := time.Now()
		c.SetReadDeadline(start.Add(8 * time.Second))
		n, err := io.Copy(io.Discard, c)
		if err != nil {
			log.Fatal(err)
		}
		duration := time.Since(start).Seconds()
		fmt.Printf("tcp_bytes=%d seconds=%.6f mbps=%.3f\n", n, duration, float64(n)*8/1e6/duration)
	case "send":
		d := net.Dialer{Timeout: time.Second, LocalAddr: &net.TCPAddr{IP: net.ParseIP("10.45.0.2")}}
		c, err := d.Dial("tcp4", addr)
		if err != nil {
			log.Fatal(err)
		}
		defer c.Close()
		buf := make([]byte, 32768)
		end := time.Now().Add(2 * time.Second)
		c.SetWriteDeadline(end.Add(3 * time.Second))
		for time.Now().Before(end) {
			if _, err = c.Write(buf); err != nil {
				log.Fatal(err)
			}
		}
	default:
		log.Fatal("unknown mode")
	}
}
