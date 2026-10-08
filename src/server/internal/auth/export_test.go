package auth

// ForgetWaste drops the fixed hash Waste made with h's parameters, so
// WasteRan(h) reports only later calls.
func ForgetWaste(h Hasher) { wasteHashes.Delete(h) }

// WasteRan reports whether Waste has run with h's parameters since
// ForgetWaste(h), so a test can prove a refusal spent a hash's time.
func WasteRan(h Hasher) bool {
	_, ok := wasteHashes.Load(h)
	return ok
}
