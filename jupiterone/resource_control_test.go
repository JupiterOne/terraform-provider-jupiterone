package jupiterone

import (
	"context"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/Khan/genqlient/graphql"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/retry"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/terraform"
	"github.com/jupiterone/terraform-provider-jupiterone/jupiterone/internal/client"
)

const testControlName = "tf-provider-acc-test-control"
const testControlResourceName = "jupiterone_control.test"

func TestControl_Basic(t *testing.T) {
	ctx := context.TODO()

	recordingClient, directClient, cleanup := setupTestClientsWithReplaySupport(ctx, t)
	defer cleanup(t)

	updatedName := "tf-provider-acc-test updated control"
	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheck(t) },
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories(recordingClient),
		CheckDestroy:             testAccCheckControlDestroy(ctx, directClient),
		Steps: []resource.TestStep{
			{
				Config: testControlBasicConfig(testControlName),
				Check: resource.ComposeTestCheckFunc(
					testAccCheckControlExists(ctx, directClient),
					resource.TestCheckResourceAttrSet(testControlResourceName, "id"),
					resource.TestCheckResourceAttr(testControlResourceName, "name", testControlName),
					resource.TestCheckResourceAttr(testControlResourceName, "description", "acceptance test control"),
					resource.TestCheckResourceAttr(testControlResourceName, "owner", "test-owner@jupiterone.com"),
					resource.TestCheckResourceAttr(testControlResourceName, "state", "DRAFT"),
				),
			},
			{
				Config: testControlBasicConfig(updatedName),
				Check: resource.ComposeTestCheckFunc(
					testAccCheckControlExists(ctx, directClient),
					resource.TestCheckResourceAttrSet(testControlResourceName, "id"),
					resource.TestCheckResourceAttr(testControlResourceName, "name", updatedName),
					resource.TestCheckResourceAttr(testControlResourceName, "description", "acceptance test control"),
					resource.TestCheckResourceAttr(testControlResourceName, "owner", "test-owner@jupiterone.com"),
					resource.TestCheckResourceAttr(testControlResourceName, "state", "DRAFT"),
				),
			},
		},
	})
}

func TestControl_Owners(t *testing.T) {
	ctx := context.TODO()

	recordingClient, directClient, cleanup := setupTestClientsWithReplaySupport(ctx, t)
	defer cleanup(t)

	checkOwners := func(owners ...string) resource.TestCheckFunc {
		checks := []resource.TestCheckFunc{
			testAccCheckControlExists(ctx, directClient),
			resource.TestCheckResourceAttr(testControlResourceName, "owner", owners[0]),
			resource.TestCheckResourceAttr(testControlResourceName, "owners.#", fmt.Sprint(len(owners))),
		}
		for i, o := range owners {
			checks = append(checks, resource.TestCheckResourceAttr(testControlResourceName, fmt.Sprintf("owners.%d", i), o))
		}
		return resource.ComposeTestCheckFunc(checks...)
	}

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheck(t) },
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories(recordingClient),
		CheckDestroy:             testAccCheckControlDestroy(ctx, directClient),
		Steps: []resource.TestStep{
			{
				Config: testControlOwnersConfig(`owners = ["test-owner@jupiterone.com", "test-co-owner@jupiterone.com"]`),
				Check:  checkOwners("test-owner@jupiterone.com", "test-co-owner@jupiterone.com"),
			},
			{
				Config: testControlOwnersConfig(`owners = ["test-co-owner@jupiterone.com", "test-owner@jupiterone.com"]`),
				Check:  checkOwners("test-co-owner@jupiterone.com", "test-owner@jupiterone.com"),
			},
			{
				ResourceName:      testControlResourceName,
				ImportState:       true,
				ImportStateVerify: true,
			},
			{
				Config: testControlOwnersConfig(`owner = "test-owner@jupiterone.com"`),
				Check:  checkOwners("test-owner@jupiterone.com"),
			},
		},
	})
}

func testControlOwnersConfig(owners string) string {
	return fmt.Sprintf(`
	provider "jupiterone" {}

	resource "jupiterone_control" "test" {
		name        = %q
		description = "acceptance test control"
		state       = "DRAFT"
		%s
	}
	`,
		testControlName, owners)
}

func testAccCheckControlExists(ctx context.Context, qlient graphql.Client) resource.TestCheckFunc {
	return func(s *terraform.State) error {
		if qlient == nil {
			return nil
		}

		duration := 10 * time.Second
		for _, r := range s.RootModule().Resources {
			if r.Type != "jupiterone_control" {
				continue
			}
			err := retry.RetryContext(ctx, duration, func() *retry.RetryError {
				id := r.Primary.ID
				_, err := client.GetControlById(ctx, qlient, id)

				if err == nil {
					return nil
				}

				if strings.Contains(err.Error(), "Could not find") || strings.Contains(err.Error(), "not found") {
					return retry.RetryableError(fmt.Errorf("Control does not exist (id=%q)", id))
				}

				return retry.NonRetryableError(err)
			})

			if err != nil {
				return err
			}
		}

		return nil
	}
}

func testAccCheckControlDestroy(ctx context.Context, qlient graphql.Client) resource.TestCheckFunc {
	return func(s *terraform.State) error {
		if qlient == nil {
			return nil
		}

		duration := 10 * time.Second
		for _, r := range s.RootModule().Resources {
			if r.Type != "jupiterone_control" {
				continue
			}
			err := retry.RetryContext(ctx, duration, func() *retry.RetryError {
				id := r.Primary.ID
				_, err := client.GetControlById(ctx, qlient, id)

				if err == nil {
					return retry.RetryableError(fmt.Errorf("Control still exists (id=%q)", id))
				}

				if strings.Contains(err.Error(), "Could not find") || strings.Contains(err.Error(), "not found") {
					return nil
				}

				return retry.NonRetryableError(err)
			})

			if err != nil {
				return err
			}
		}

		return nil
	}
}

func testControlBasicConfig(name string) string {
	return fmt.Sprintf(`
	provider "jupiterone" {}

	resource "jupiterone_control" "test" {
		name        = %q
		description = "acceptance test control"
		owner       = "test-owner@jupiterone.com"
		state       = "DRAFT"
	}
	`,
		name)
}
