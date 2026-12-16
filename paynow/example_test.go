package paynow_test

import (
	"context"
	"fmt"
	"log"
	"os"

	"github.com/AlesixDev/paynow-go/paynow"
	"github.com/AlesixDev/paynow-go/paynow/management"
)

func ExampleCreateManagementClient() {
	client, err := paynow.CreateManagementClient(
		os.Getenv("PAYNOW_API_KEY"),
		os.Getenv("PAYNOW_STORE_ID"),
	)

	if err != nil {
		log.Fatal(err)
	}

	session, err := client.Checkout.CreateCheckoutSession(context.Background(), management.CreateCheckoutSessionManagementDto{
		CustomerID: "411486491630370816",
		Lines: []management.CreateCheckoutSessionLineManagementDto{
			{
				ProductID: paynow.Ptr("411486491630370817"),
				Quantity:  1,
			},
		},
	})

	if err != nil {
		log.Fatal(err)
	}

	// Redirect the customer to this URL.
	fmt.Println(session.URL)
}
