package webhook

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"strconv"
)

func SignPayload(
	secret []byte,
	timestamp int64,
	body []byte,
) (string, error) {
	if len(secret) == 0 {
		return "", fmt.Errorf("signing secret is required")
	}

	if timestamp <= 0 {
		return "", fmt.Errorf("timestamp must be positive")
	}

	signingInput := make([]byte, 0, 20+len(body))
	signingInput = strconv.AppendInt(signingInput, timestamp, 10)
	signingInput = append(signingInput, '.')
	signingInput = append(signingInput, body...)

	mac := hmac.New(sha256.New, secret)
	_, _ = mac.Write(signingInput)

	signature := hex.EncodeToString(mac.Sum(nil))

	return "v1=" + signature, nil

}
