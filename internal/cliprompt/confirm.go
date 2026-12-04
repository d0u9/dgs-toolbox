package cliprompt

import (
	"bufio"
	"fmt"
	"io"
	"strings"
)

// Confirm prints a prompt and recognizes y or yes, including on the final
// line of an input without a newline.
func Confirm(in io.Reader, out io.Writer, prompt string) bool {
	fmt.Fprint(out, prompt)
	answer, _ := bufio.NewReader(in).ReadString('\n')
	answer = strings.ToLower(strings.TrimSpace(answer))
	return answer == "y" || answer == "yes"
}
