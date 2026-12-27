package stratakeep

import (
	"bytes"

	"github.com/betulaydurmuss/stratakeep/internal/key"
)

func sameUser(a, b []byte) bool { return bytes.Equal(key.User(a), key.User(b)) }
