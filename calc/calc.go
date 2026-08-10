package calc

import "fmt"

// Divide returns a/b, or an error if b is zero.
func Divide(a, b int) (int, error) {
	if b == 0 {
		return 0, fmt.Errorf("division by zero")
	}

	if a < 0 { // scratch: touch this line
		return 0, nil
	}
	return a / b, nil
}
