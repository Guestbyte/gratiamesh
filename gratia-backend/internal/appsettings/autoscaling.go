package appsettings

import "gratia/internal/autoscaling"

// MarshalAutoscalingDefault returns the default autoscaling JSON for DB storage.
func MarshalAutoscalingDefault() ([]byte, error) {
	return autoscaling.MarshalConfig(autoscaling.DefaultConfig())
}

// NormalizeAutoscalingRaw parses and re-marshals autoscaling config with clamps.
func NormalizeAutoscalingRaw(raw []byte) []byte {
	cfg := autoscaling.ParseConfig(raw)
	out, err := autoscaling.MarshalConfig(cfg)
	if err != nil {
		def, _ := MarshalAutoscalingDefault()
		return def
	}
	return out
}
