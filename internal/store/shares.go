package store

import (
	"crypto/rand"
	"database/sql"
	"fmt"
	"math/big"
	"strings"
	"time"

	"researchd/internal/model"
)

// maxShareTTL 是分享密钥的有效期上限：再长就不如直接给一份导出了。
const maxShareTTL = 365 * 24 * time.Hour

// ShareExpired 判断分享是否已经过期。空字符串表示永久有效。
func ShareExpired(expiresAt string) bool {
	expiresAt = strings.TrimSpace(expiresAt)
	if expiresAt == "" {
		return false
	}
	t, err := time.Parse(time.RFC3339, expiresAt)
	if err != nil {
		return true
	}
	return !Now().Before(t)
}

// DeckShare 读一份演示当前的分享。没有分享时返回 (nil, nil)。
func (s *Store) DeckShare(deckID string) (*model.DeckShare, error) {
	var sh model.DeckShare
	err := s.DB.QueryRow(`SELECT deck_id, key, COALESCE(expires_at,''), created_at
		FROM deck_shares WHERE deck_id=?`, deckID).
		Scan(&sh.DeckID, &sh.Key, &sh.ExpiresAt, &sh.CreatedAt)
	if err == sql.ErrNoRows {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	sh.Expired = ShareExpired(sh.ExpiresAt)
	return &sh, nil
}

// CreateDeckShare 生成一条新分享，已有分享会被替换：旧密钥立即失效。
// ttl 为 0 表示永久有效。
func (s *Store) CreateDeckShare(deckID string, ttl time.Duration) (*model.DeckShare, error) {
	if ttl < 0 || ttl > maxShareTTL {
		return nil, fmt.Errorf("有效期最多一年")
	}
	var one int
	if err := s.DB.QueryRow(`SELECT 1 FROM decks WHERE id=?`, deckID).Scan(&one); err != nil {
		if err == sql.ErrNoRows {
			return nil, fmt.Errorf("演示不存在")
		}
		return nil, err
	}

	expires := ""
	if ttl > 0 {
		expires = Now().Add(ttl).Format(time.RFC3339)
	}
	now := Now().Format(time.RFC3339)

	// 六位数字密钥只有 100 万种，换一份演示时要避开已占用的号。
	var key string
	for i := 0; i < 20; i++ {
		k, err := sixDigitKey()
		if err != nil {
			return nil, err
		}
		var n int
		if err := s.DB.QueryRow(`SELECT COUNT(*) FROM deck_shares WHERE key=?`, k).Scan(&n); err != nil {
			return nil, err
		}
		if n == 0 {
			key = k
			break
		}
	}
	if key == "" {
		return nil, fmt.Errorf("密钥生成失败，请重试")
	}

	if _, err := s.DB.Exec(`INSERT INTO deck_shares(deck_id, key, expires_at, created_at)
		VALUES(?,?,?,?)
		ON CONFLICT(deck_id) DO UPDATE SET
			key=excluded.key, expires_at=excluded.expires_at, created_at=excluded.created_at`,
		deckID, key, expires, now); err != nil {
		return nil, err
	}
	return &model.DeckShare{
		DeckID: deckID, Key: key, ExpiresAt: expires, CreatedAt: now,
	}, nil
}

// DeleteDeckShare 关闭分享，旧链接立刻失效。
func (s *Store) DeleteDeckShare(deckID string) error {
	_, err := s.DB.Exec(`DELETE FROM deck_shares WHERE deck_id=?`, deckID)
	return err
}

func sixDigitKey() (string, error) {
	n, err := rand.Int(rand.Reader, big.NewInt(1000000))
	if err != nil {
		return "", err
	}
	return fmt.Sprintf("%06d", n.Int64()), nil
}
