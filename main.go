package main

import (
	"encoding/json"
	commonUser "fh-automation/common/user"
	queryParams "fh-automation/queryparams"
	"log"
	"strings"
	"time"

	commonEligibility "fh-automation/common/eligibility"
	commonExcel "fh-automation/common/excel"
	commonTransaction "fh-automation/common/transaction"
	"fh-automation/helper"

	"github.com/go-resty/resty/v2"
)

const (
	excelFilePath = "njm.xlsx"
	sheetName     = "njm"
	logCSVFile    = "njm_result.csv"
	photoPath     = "receipt.png"
)

func main() {
	logFile, csvWriter := helper.InitCSVLog(logCSVFile)
	defer func() {
		csvWriter.Flush()
		logFile.Close()
	}()

	admin := commonUser.GetUser()
	client := resty.New()

	adminRes, err := commonUser.LoginUser(client, admin)
	if err != nil {
		log.Fatal("respData is nil, error:", err)
	}
	adminToken := adminRes.Data.AccessToken

	users, err := commonExcel.ReadNjmFromExcel(excelFilePath, sheetName)
	if err != nil {
		log.Fatalf("Failed to read Excel: %v", err)
	}

	for _, user := range users {
		timestamp := time.Now().Format("2006-01-02 15:04:05")

		eligibilityParams := queryParams.EligibilityParams{
			TransactionType: user.TypeTransaction,
			Location:        helper.ConvertLocation(user.LocationOn),
			Phone:           helper.PhoneEligibility(user.Phone),
		}
		eligibilityRes, err := commonEligibility.Eligibility(client, adminToken, eligibilityParams)
		if err != nil {
			log.Fatal("respData is nil, error:", err)
		}

		eligibilityTransactionType := helper.ExtractTransactionType(eligibilityRes.Meta.Message)
		if !strings.EqualFold(eligibilityTransactionType, "NJM") {
			csvWriter.Write([]string{user.Email, "failed", "Invalid transaction type: " + eligibilityTransactionType, timestamp})
			log.Printf("Skipping user %s due to invalid transaction type: %s", user.Email, eligibilityTransactionType)
			continue
		}
		log.Printf("Eligibility - %s - %s :\n%s\n", user.Email, user.Phone, eligibilityTransactionType)

		createRes, err := commonTransaction.WebTransactionCreate(client, adminToken, user)
		if err != nil {
			csvWriter.Write([]string{user.Email, err.Error(), timestamp})
			continue
		}
		log.Printf("Create draft - %s - %s :\n%s\n", user.Email, user.Phone, createRes.Data.TransID)

		transID := createRes.Data.TransID
		respData, err := commonTransaction.WebTransactionPaid(client, adminToken, transID, photoPath, user)
		if err != nil {
			csvWriter.Write([]string{user.Email, err.Error(), timestamp})
			continue
		}
		log.Printf("Paid transaction - %s - %s :\n%s\n", user.Email, user.Phone, respData.Data.TransID)
		// Success
		respJSON, _ := json.Marshal(respData)
		log.Printf("Response - %s - %s :\n%s\n", user.Email, user.Phone, string(respJSON))
		csvWriter.Write([]string{user.Email, user.Phone, "TransID : " + respData.Data.TransID, timestamp})
	}
	log.Println("✅ Finished processing all users.")
}
