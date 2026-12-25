package cli

import "os"

// ArtifactsEnv turns artifacts on, for those who work on them. Without it,
// Swarble runs with none: agents get none of their tools and aren't told of
// them, the API has none of their routes, and the web UI shows none of them.
// Artifacts already made stay in the data folder, as they are.
const ArtifactsEnv = "SWARBLE_ARTIFACTS"

// artifactsOn says whether Swarble runs with artifacts: if ArtifactsEnv is 1.
func artifactsOn() bool {
	return os.Getenv(ArtifactsEnv) == "1"
}
