# Planted provider of the review test

`providers/demo/` holds a planted defect for each part of each search of the [provider review](../../../../.agents/skills/distill-a-provider/review.md), such as each word of an alternation.
Beside each defect, a look-alike line is right, such as a call inside the client.
[review_test.go](../../review_test.go) runs each command of the review here, and names the line that a check misses.
The files never build: the test reads them only as text.
