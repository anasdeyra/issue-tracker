package issue

// idAlphabet has 30 characters: no 0, 1, i, l, o or u (ID-1).
const idAlphabet = "23456789abcdefghjkmnpqrstvwxyz"

// ValidID reports whether s matches the ID grammar (ID-1): at least four
// characters from the ID alphabet.
func ValidID(s string) bool {
	if len(s) < 4 {
		return false
	}
	for i := 0; i < len(s); i++ {
		if !isIDChar(s[i]) {
			return false
		}
	}
	return true
}

func isIDChar(c byte) bool {
	for i := 0; i < len(idAlphabet); i++ {
		if idAlphabet[i] == c {
			return true
		}
	}
	return false
}
