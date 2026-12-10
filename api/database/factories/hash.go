package factories

import "golang.org/x/crypto/bcrypt"

func mustHash(pw string) string {
	b, err := bcrypt.GenerateFromPassword([]byte(pw), 4)
	if err != nil {
		panic(err)
	}
	return string(b)
}
