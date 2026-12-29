package text

import (
	"fmt"
	"strings"
)

type integer interface {
	~int | ~int64
}

func Plural[N integer](n N, singular, plural string) string {
	if n == 1 {
		return singular
	}

	return plural
}

func Count[N integer](n N, singular, plural string) string {
	return fmt.Sprintf("%d %s", n, Plural(n, singular, plural))
}

func Number[N integer](n N) string {
	digits := fmt.Sprint(n)

	sign := ""
	if n < 0 {
		sign, digits = "-", digits[1:]
	}

	var b strings.Builder

	for i, digit := range digits {
		if i > 0 && (len(digits)-i)%3 == 0 {
			b.WriteByte('.')
		}

		b.WriteRune(digit)
	}

	return sign + b.String()
}
