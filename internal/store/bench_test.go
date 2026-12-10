package store

import (
	"fmt"
	"path/filepath"
	"strings"
	"testing"
)

func BenchmarkListWithLargeShelves(b *testing.B) {
	db, err := Open(filepath.Join(b.TempDir(), "bench.db"))
	if err != nil {
		b.Fatal(err)
	}
	defer db.Close()

	// Build a realistic ~120 KB bookshelf JSON array (~400 books).
	var sb strings.Builder
	sb.WriteByte('[')
	for i := range 400 {
		if i > 0 {
			sb.WriteByte(',')
		}
		fmt.Fprintf(&sb, `{"bookId":"3300%06d","title":"示例书籍标题 %d","author":"作者 %d","cover":"https://cdn.example.com/cover/%d.jpg","intro":"这是一段用于模拟真实书架缓存大小的简介文本内容，测试列表查询是否避免读取大字段。","format":"epub"}`, i, i, i, i)
	}
	sb.WriteByte(']')
	shelf := []byte(sb.String())

	for i := range 10 {
		vid := fmt.Sprintf("1000%d", i)
		if err := Save(db, &Credential{Vid: vid, RefreshToken: "rt", DeviceID: "dev", AccessToken: "at"}); err != nil {
			b.Fatal(err)
		}
		if err := SaveDetailsCache(db, vid, []byte(`{"userVid":"`+vid+`","name":"用户","avatar":"https://a.test/1.png"}`), []byte(`{"expired":0,"remainTime":86400}`), shelf); err != nil {
			b.Fatal(err)
		}
	}

	b.ResetTimer()
	for b.Loop() {
		list, err := List(db)
		if err != nil || len(list) != 10 {
			b.Fatalf("List: len=%d err=%v", len(list), err)
		}
	}
}

func BenchmarkListLogsByLevel(b *testing.B) {
	db, err := Open(filepath.Join(b.TempDir(), "logs.db"))
	if err != nil {
		b.Fatal(err)
	}
	defer db.Close()

	tx, err := db.Begin()
	if err != nil {
		b.Fatal(err)
	}
	stmt, err := tx.Prepare(`INSERT INTO perapera_log (ts, level, source, vid, message) VALUES (?, ?, 'farm', '10001', 'heartbeat ok')`)
	if err != nil {
		b.Fatal(err)
	}
	for i := range 20000 {
		lvl := "info"
		if i%500 == 0 {
			lvl = "error"
		}
		if _, err := stmt.Exec(1700000000+int64(i), lvl); err != nil {
			b.Fatal(err)
		}
	}
	stmt.Close()
	if err := tx.Commit(); err != nil {
		b.Fatal(err)
	}

	b.ResetTimer()
	for b.Loop() {
		rows, err := ListLogs(db, "", "error", 50)
		if err != nil || len(rows) == 0 {
			b.Fatalf("ListLogs: len=%d err=%v", len(rows), err)
		}
	}
}

func BenchmarkOpenExistingDB(b *testing.B) {
	path := filepath.Join(b.TempDir(), "reopen.db")
	db, err := Open(path)
	if err != nil {
		b.Fatal(err)
	}
	db.Close()

	b.ResetTimer()
	for b.Loop() {
		d, err := Open(path)
		if err != nil {
			b.Fatal(err)
		}
		d.Close()
	}
}
