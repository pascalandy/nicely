# Documentation

This part of the [core rule index](README.md) holds the rules for pinned documentation and fenced examples.

| ID | Rule | Source | Enforced by |
|---|---|---|---|
| S65 | Template documentation links use the selected revision. Bundled provider documentation uses the running release tag, or main for development | [Version pins][repository-versions], [bundled skills][skill-spec] | [Source links test][revision-sources], [render test][revision-render], [bundled links test][revision-bundled] |
| S75 | Fenced examples contribute no headings, links or code declarations. Prose after a closing fence still counts | [Documentation](../dev-preferences.md#keep-the-docs-a-tower) | [Markdown tests](../../../tools/cmd/plan/markdown_test.go) |

[repository-versions]: ../contract/provider-repository/versions.md
[skill-spec]: ../../../providers/skill/spec/nicely.md
[revision-sources]: ../../../tools/cmd/plan/template_links_test.go
[revision-render]: ../../../scripts/template-repository-test.sh
[revision-bundled]: ../../../providers/skill/bundled_test.go
