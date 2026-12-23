package i18n

// OutsideError returns the clipped message of an outside error.
// Use it only for OS, library, or wrapped-tool errors that a translated message quotes.
// Never pass an error built from Nicely's own English prose.
func OutsideError(err error) string {
	if err == nil {
		return ""
	}
	return Clip(err.Error())
}
