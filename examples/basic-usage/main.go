package main

import (
	"context"
	"errors"
	"fmt"
	"log"
	"os"

	dotenv "github.com/dotenvcloud/sdk-go"
)

func main() {
	client := newClient()
	ctx := context.Background()

	if orgs := listOrganizations(ctx, client); len(orgs) > 0 {
		if projects := listProjects(ctx, client); len(projects) > 0 {
			showSecrets(ctx, client, projects[0].Slug)
			showEncryptionKey(ctx, client, projects[0].Slug)
		}
	}

	showErrorHandling(ctx, client)
	showEncryption()
}

func newClient() *dotenv.Client {
	// Get API key from environment
	apiKey := os.Getenv("DOTENV_API_KEY")
	if apiKey == "" {
		log.Fatal("DOTENV_API_KEY environment variable is required")
	}

	// Get organization from environment
	organization := os.Getenv("DOTENV_ORGANIZATION")
	if organization == "" {
		log.Fatal("DOTENV_ORGANIZATION environment variable is required")
	}

	// Initialize client with API key and organization
	opts := []dotenv.ClientOption{
		dotenv.WithAPIKey(apiKey),
		dotenv.WithOrganization(organization),
	}

	// For development with https://dotenv.test
	if os.Getenv("DOTENV_BASE_URL") != "" {
		opts = append(opts, dotenv.WithBaseURL(os.Getenv("DOTENV_BASE_URL")))
	}

	return dotenv.NewClient(opts...)
}

// Example 1: List organizations
func listOrganizations(ctx context.Context, client *dotenv.Client) []*dotenv.Organization {
	fmt.Println("=== Organizations ===")
	orgs, _, err := client.Organizations.List(ctx, nil)
	if err != nil {
		log.Printf("Error listing organizations: %v", err)
		return nil
	}
	for _, org := range orgs {
		fmt.Printf("Organization: %s (%s) - Status: %s\n", org.Name, org.ULID, org.Status)
	}
	return orgs
}

// Example 2: List projects for the organization set in the client
func listProjects(ctx context.Context, client *dotenv.Client) []*dotenv.Project {
	fmt.Println("\n=== Projects ===")
	projects, _, err := client.Projects.List(ctx, nil)
	if err != nil {
		log.Printf("Error listing projects: %v", err)
		return nil
	}
	for _, project := range projects {
		fmt.Printf("Project: %s (%s) - Secrets: %d\n",
			project.Name, project.Slug, project.SecretCount)
	}
	return projects
}

// Example 3: Get secrets for a project
func showSecrets(ctx context.Context, client *dotenv.Client, project string) {
	fmt.Println("\n=== Secrets ===")
	secretsResp, _, err := client.Secrets.GetProjectSecrets(ctx, project, "", "")
	if err != nil {
		log.Printf("Error getting secrets: %v", err)
		return
	}
	fmt.Printf("Found %d levels of secrets\n", len(secretsResp.Data.Attributes.Levels))
	for level, data := range secretsResp.Data.Attributes.Levels {
		fmt.Printf("  - Level: %s (encrypted: %v, source: %s)\n",
			level, data.Encrypted, data.Source)
	}
}

// Example 4: Get encryption key
func showEncryptionKey(ctx context.Context, client *dotenv.Client, project string) {
	fmt.Println("\n=== Encryption Key ===")
	encKey, _, err := client.Encryption.GetEncryptionKey(ctx, project)
	if err != nil {
		log.Printf("Error getting encryption key: %v", err)
		return
	}
	fmt.Printf("Encryption key active: %v\n", encKey.IsActive)
	fmt.Printf("Client managed: %v\n", encKey.IsClientManaged)
}

// Example 5: Error handling
func showErrorHandling(ctx context.Context, client *dotenv.Client) {
	fmt.Println("\n=== Error Handling ===")
	_, _, err := client.Projects.Get(ctx, "non-existent-project")
	if err == nil {
		return
	}
	switch {
	case dotenv.IsNotFound(err):
		fmt.Println("Project not found (expected)")
	case dotenv.IsUnauthorized(err):
		fmt.Println("Unauthorized - check your API key")
	case dotenv.IsRateLimited(err):
		if rateLimitErr, ok := errors.AsType[*dotenv.ErrRateLimited](err); ok {
			fmt.Printf("Rate limited - retry after %d seconds\n", rateLimitErr.RetryAfter)
		}
	default:
		fmt.Printf("Other error: %v\n", err)
	}
}

// Example 6: Encryption/Decryption
func showEncryption() {
	fmt.Println("\n=== Encryption Example ===")

	// A client-managed project stores a salt and iteration count with its key
	// proof; the data key is derived from the key and those two values.
	key := "my-project-key"
	salt, _, iterations, err := dotenv.GenerateKeyProof(key)
	if err != nil {
		log.Fatal(err)
	}

	// Encrypt some data
	secret := "my-database-password"
	encrypted, err := dotenv.EncryptWithKey(secret, key, salt, iterations)
	if err != nil {
		log.Fatal(err)
	}

	fmt.Printf("Original: %s\n", secret)
	fmt.Printf("Encrypted: %s\n", encrypted)

	// Decrypt
	decrypted, err := dotenv.DecryptWithKey(encrypted, key, salt, iterations)
	if err != nil {
		log.Fatal(err)
	}

	fmt.Printf("Decrypted: %s\n", decrypted)
	fmt.Printf("Match: %v\n", secret == decrypted)
}
