package cmd

import (
	"bufio"
	"fmt"
	"os"
	"os/exec"
	"regexp"
	"strings"
)

// CheckAndUpdateVersion compares the current version with the required version
// and prompts the user to update if they don't match.
// Returns true if the program should continue, false if it should exit.
func CheckAndUpdateVersion(requiredVersion string) (bool, error) {
	if requiredVersion == "" {
		return true, nil
	}

	currentVersion := getVersion()

	// Normalize versions for comparison (remove 'v' prefix if present)
	normalizedRequired := normalizeVersion(requiredVersion)
	normalizedCurrent := normalizeVersion(currentVersion)

	if versionsCompatible(normalizedCurrent, normalizedRequired) {
		return true, nil
	}

	// Special case: if current is "dev", we're running a development build
	if currentVersion == "dev" {
		fmt.Printf("⚠️  Running development build. Config specifies version %s\n", requiredVersion)
		fmt.Print("Continue anyway? [y/N]: ")
		if !promptYesNo() {
			return false, nil
		}
		return true, nil
	}

	fmt.Printf("\n⚠️  Version mismatch detected!\n")
	fmt.Printf("   Current version:  %s\n", currentVersion)
	fmt.Printf("   Required version: %s\n", requiredVersion)
	fmt.Println()

	// Ask user if they want to update
	fmt.Printf("Would you like to update forge to version %s? [y/N]: ", requiredVersion)
	if !promptYesNo() {
		fmt.Println("Aborting. Please update manually or change forgeVersion in your config.")
		return false, nil
	}

	// Perform the update
	if err := updateForge(requiredVersion); err != nil {
		return false, fmt.Errorf("failed to update forge: %w", err)
	}

	fmt.Println()
	fmt.Printf("✅ Successfully updated to version %s\n", requiredVersion)
	fmt.Println("Please re-run your command.")
	return false, nil
}

// normalizeVersion removes the 'v' prefix from a version string if present
func normalizeVersion(version string) string {
	return strings.TrimPrefix(version, "v")
}

// Only actual git-describe build suffixes are compatible with the tag.
// A semantic prerelease must never satisfy its corresponding stable pin.
var describeSuffix = regexp.MustCompile(`^(?:-[1-9][0-9]*-g[0-9a-f]{7,40})?(?:-dirty)?package cmd

import (
	"bufio"
	"fmt"
	"os"
	"os/exec"
	"regexp"
	"strings"
)

// CheckAndUpdateVersion compares the current version with the required version
// and prompts the user to update if they don't match.
// Returns true if the program should continue, false if it should exit.
func CheckAndUpdateVersion(requiredVersion string) (bool, error) {
	if requiredVersion == "" {
		return true, nil
	}

	currentVersion := getVersion()

	// Normalize versions for comparison (remove 'v' prefix if present)
	normalizedRequired := normalizeVersion(requiredVersion)
	normalizedCurrent := normalizeVersion(currentVersion)

	if versionsCompatible(normalizedCurrent, normalizedRequired) {
		return true, nil
	}

	// Special case: if current is "dev", we're running a development build
	if currentVersion == "dev" {
		fmt.Printf("⚠️  Running development build. Config specifies version %s\n", requiredVersion)
		fmt.Print("Continue anyway? [y/N]: ")
		if !promptYesNo() {
			return false, nil
		}
		return true, nil
	}

	fmt.Printf("\n⚠️  Version mismatch detected!\n")
	fmt.Printf("   Current version:  %s\n", currentVersion)
	fmt.Printf("   Required version: %s\n", requiredVersion)
	fmt.Println()

	// Ask user if they want to update
	fmt.Printf("Would you like to update forge to version %s? [y/N]: ", requiredVersion)
	if !promptYesNo() {
		fmt.Println("Aborting. Please update manually or change forgeVersion in your config.")
		return false, nil
	}

	// Perform the update
	if err := updateForge(requiredVersion); err != nil {
		return false, fmt.Errorf("failed to update forge: %w", err)
	}

	fmt.Println()
	fmt.Printf("✅ Successfully updated to version %s\n", requiredVersion)
	fmt.Println("Please re-run your command.")
	return false, nil
}

// normalizeVersion removes the 'v' prefix from a version string if present
func normalizeVersion(version string) string {
	return strings.TrimPrefix(version, "v")
}

)

func versionsCompatible(current, required string) bool {
	if current == required {
		return true
	}
	if !strings.HasPrefix(current, required+"-") {
		return false
	}
	return describeSuffix.MatchString(strings.TrimPrefix(current, required))
}

// promptYesNo reads a yes/no response from stdin
// Returns true for 'y' or 'Y', false otherwise
func promptYesNo() bool {
	reader := bufio.NewReader(os.Stdin)
	response, err := reader.ReadString('\n')
	if err != nil {
		return false
	}
	response = strings.TrimSpace(strings.ToLower(response))
	return response == "y" || response == "yes"
}

// updateForge runs go install to update to the specified version
func updateForge(version string) error {
	// Ensure version has 'v' prefix for go install
	if !strings.HasPrefix(version, "v") {
		version = "v" + version
	}

	installPath := fmt.Sprintf("github.com/JacobDoucet/forge@%s", version)

	fmt.Printf("Running: go install %s\n", installPath)

	cmd := exec.Command("go", "install", installPath)
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr

	if err := cmd.Run(); err != nil {
		return fmt.Errorf("go install failed: %w", err)
	}

	return nil
}
