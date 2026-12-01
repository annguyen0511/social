// Command vapid prints a fresh VAPID key pair for push notifications, in the
// form deploy/.env expects. Run it once per deployment; changing the keys
// later invalidates every browser's existing subscription.
//
// Lệnh vapid in ra một cặp khoá VAPID mới cho thông báo đẩy, đúng dạng mà
// deploy/.env cần. Chạy một lần cho mỗi bản triển khai; đổi khoá về sau sẽ
// làm mọi đăng ký sẵn có của các trình duyệt mất hiệu lực.
package main

import (
	"fmt"
	"log"

	"github.com/SherClockHolmes/webpush-go"
)

func main() {
	private, public, err := webpush.GenerateVAPIDKeys()
	if err != nil {
		log.Fatal(err)
	}
	fmt.Printf("VAPID_PUBLIC_KEY=%s\nVAPID_PRIVATE_KEY=%s\n", public, private)
}
