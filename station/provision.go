package station

import (
	"context"
	"fmt"

	anf "anandfactory/sdk"
)

type ProvisionParams struct {
	ProductID    string            `json:"product_id"`
	PersistentID string            `json:"persistent_id"`
	RevisionID   string            `json:"revision_id,omitempty"`
	ProgramID    string            `json:"program_id,omitempty"`
	RunID        string            `json:"run_id,omitempty"`
	HardwareIDs  map[string]string `json:"hardware_ids,omitempty"`
}

type ProvisionResult struct {
	DeviceID       string
	Serial         string
	ActivationCode string
	TrackingCode   string
	Created        bool
	Warnings       []string
}

func Provision(ctx context.Context, persistentID string, hwIDs map[string]string) (*ProvisionResult, error) {
	c := Platform()
	if c == nil {
		return nil, fmt.Errorf("platform client not available")
	}
	stationUUID := ANFStationUUID
	if stationUUID == "" {
		return nil, fmt.Errorf("station UUID not configured")
	}

	params := anf.ProvisionParams{
		ProductID:    ANFProductID,
		PersistentID: persistentID,
		RevisionID:   ANFRevisionID,
		ProgramID:    ANFProgramID,
		HardwareIDs:  hwIDs,
	}

	result, err := c.StationProvision(ctx, stationUUID, params)
	if err != nil {
		return nil, err
	}

	pr := &ProvisionResult{
		Created:        result.Created,
		Serial:         result.Serial,
		ActivationCode: result.ActivationCode,
		Warnings:       result.Warnings,
	}
	if result.Device != nil {
		pr.DeviceID = result.Device.ID
		if pr.Serial == "" {
			pr.Serial = result.Device.Serial
		}
		pr.TrackingCode = result.Device.TrackingCode
	}

	if pr.TrackingCode == "" && pr.DeviceID != "" {
		if dev, err := c.GetDevice(ctx, pr.DeviceID); err == nil && dev.TrackingCode != "" {
			pr.TrackingCode = dev.TrackingCode
		}
	}

	return pr, nil
}
