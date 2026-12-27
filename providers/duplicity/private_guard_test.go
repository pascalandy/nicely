package duplicity

import (
	"testing"

	"github.com/pascalandy/nicely/sdk/providertest"
)

func TestPrivateGuard(t *testing.T) {
	c, _ := fixture(t, `for last in "$@"; do :; done
/bin/mkdir "$last/sub"
printf saved > "$last/sub/item"
/bin/chmod 755 "$last" "$last/sub"
/bin/chmod 644 "$last/sub/item"
echo 'Duplicity backup complete.'`)
	providertest.PrivateOutput(t, Provider, "duplicity restore", c, c.Args[1])
}
