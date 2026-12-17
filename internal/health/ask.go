// Ask: the question compose asks through "<program> healthcheck": is the running copy ready?

package health

import (
	"context"
	"fmt"
	"net/http"
)

// askTimeout is how long Ask waits for an answer: longer than checkTimeout, so a slow check is reported as
// "not ready" by the running copy rather than as no answer at all.
const askTimeout = 2 * checkTimeout

// Ask sends GET url (the running copy's own /readyz) and returns nil if the answer is 200, otherwise an error
// saying what happened. It is called by the second copy of the program that Docker starts as "<program>
// healthcheck" (ADR 0015 rule 3): that copy only asks this one question and exits, 0 for nil and 1 for an error.
func Ask(url string) error {
	ctx, cancel := context.WithTimeout(context.Background(), askTimeout)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return fmt.Errorf("health question: %w", err)
	}
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		return fmt.Errorf("no answer from %s: %w", url, err) // not running yet, crashed, or stuck
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return fmt.Errorf("%s answered %d %s", url, res.StatusCode, http.StatusText(res.StatusCode))
	}
	return nil
}
