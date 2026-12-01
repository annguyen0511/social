package realtime

import (
	"sync"
	"testing"
	"time"
)

// Bỏ đăng ký phải xoá sạch dấu vết. Một bản ghi sống lâu hơn kết nối sẽ làm
// Online() kể tên người đã đóng tab từ lâu, và map thì phình mãi — một kiểu
// rò rỉ không bao giờ tự báo.
//
// Unsubscribing has to leave nothing behind. An entry outliving its
// connection makes Online() name people whose tab closed long ago, and the
// map grows forever — a leak that never announces itself.
func TestUnsubscribeLeavesNothingBehind(t *testing.T) {
	h := New()

	_, offA := h.Subscribe(7)
	_, offB := h.Subscribe(7)

	if got := h.Online(); len(got) != 1 || got[0] != 7 {
		t.Fatalf("hai tab cùng một người phải là một mục Online, nhận %v", got)
	}

	offA()
	if got := h.Online(); len(got) != 1 {
		t.Fatalf("còn một tab thì vẫn phải online, nhận %v", got)
	}

	offB()
	if got := h.Online(); len(got) != 0 {
		t.Fatalf("đóng hết tab thì phải biến mất khỏi Online, nhận %v", got)
	}
	if n := len(h.clients); n != 0 {
		t.Fatalf("map phải rỗng hẳn, còn %d mục", n)
	}
}

// Mỗi tab của một người đều phải nhận được, không chỉ tab đầu tiên.
// Every tab a person has open must receive it, not only the first.
func TestPublishReachesEveryTab(t *testing.T) {
	h := New()
	a, offA := h.Subscribe(7)
	b, offB := h.Subscribe(7)
	defer offA()
	defer offB()

	h.Publish(7, Event{Kind: KindFeed})

	for i, ch := range []<-chan Event{a, b} {
		select {
		case e := <-ch:
			if e.Kind != KindFeed {
				t.Fatalf("tab %d nhận sai loại: %q", i, e.Kind)
			}
		default:
			t.Fatalf("tab %d không nhận được gì", i)
		}
	}
}

// Gửi tới người không kết nối, hoặc tới người khác, đều không được chạm vào
// kênh của ai.
//
// Publishing to somebody not connected, or to somebody else, must not touch
// anyone's channel.
func TestPublishIsAddressed(t *testing.T) {
	h := New()
	ch, off := h.Subscribe(7)
	defer off()

	h.Publish(8, Event{Kind: KindNotification})
	h.Publish(999, Event{Kind: KindNotification})

	select {
	case e := <-ch:
		t.Fatalf("nhận nhầm sự kiện của người khác: %+v", e)
	default:
	}
}

// Một client đã thôi đọc không được giữ chân người gửi. Đây là điều kiện để
// một tab treo không làm chậm request của tất cả mọi người.
//
// A client that has stopped reading must not hold the sender up. This is
// what keeps one frozen tab from slowing every other request down.
func TestPublishDoesNotBlockOnAFullClient(t *testing.T) {
	h := New()
	_, off := h.Subscribe(7)
	defer off()

	done := make(chan struct{})
	go func() {
		// Nhiều hơn hẳn sức chứa của buffer, và không ai đọc.
		// Far more than the buffer holds, with nobody reading.
		for i := 0; i < buffer*10; i++ {
			h.Publish(7, Event{Kind: KindFeed})
		}
		close(done)
	}()

	// Phải có hạn chờ thật. Thiếu nó thì một Publish bị chặn sẽ làm test
	// treo cho tới khi hết giờ, chứ không báo hỏng ở đúng chỗ.
	//
	// A real deadline is needed. Without one a blocked Publish hangs the
	// test until the whole run times out, instead of failing where it broke.
	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("Publish bị chặn bởi một client không đọc")
	}
}

// Đăng ký và bỏ đăng ký từ nhiều goroutine cùng lúc trong khi đang gửi.
// Chạy với -race thì đây là phép kiểm khoá.
//
// Subscribing and unsubscribing from several goroutines while publishing.
// Under -race this is the lock test.
func TestConcurrentUse(t *testing.T) {
	h := New()
	var wg sync.WaitGroup

	for i := 0; i < 20; i++ {
		wg.Add(1)
		go func(id int64) {
			defer wg.Done()
			ch, off := h.Subscribe(id % 5)
			go func() {
				for range ch {
				}
			}()
			h.Publish(id%5, Event{Kind: KindFeed})
			h.Online()
			off()
		}(int64(i))
	}
	wg.Wait()

	if n := len(h.clients); n != 0 {
		t.Fatalf("sau khi mọi kết nối đóng, map phải rỗng, còn %d", n)
	}
}

// Online theo từng người: mở tab là online, đóng tab cuối là không.
// Online per person: a tab open means online, closing the last one means not.
func TestIsOnline(t *testing.T) {
	h := New()
	if h.IsOnline(7) {
		t.Fatal("chưa kết nối mà đã online")
	}
	_, off := h.Subscribe(7)
	if !h.IsOnline(7) || h.IsOnline(8) {
		t.Fatal("IsOnline sai người")
	}
	off()
	if h.IsOnline(7) {
		t.Fatal("đóng tab rồi vẫn online")
	}
}
