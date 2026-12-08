package lut

import (
	"errors"
	"fmt"
	"regexp"
	"strings"
)

// A GSTIN is fifteen characters: a two-digit state code, the holder's
// ten-character PAN, an entity number for that PAN in that state, a default
// letter (Z today) and a check character.
var gstinShape = regexp.MustCompile(`^[0-9]{2}[A-Z]{5}[0-9]{4}[A-Z][1-9A-Z][A-Z0-9][0-9A-Z]$`)

const base36 = "0123456789ABCDEFGHIJKLMNOPQRSTUVWXYZ"

// NormaliseGSTIN upper-cases and strips spaces, the usual copy-paste damage.
func NormaliseGSTIN(raw string) string {
	return strings.ToUpper(strings.Join(strings.Fields(raw), ""))
}

// GSTINCheckChar computes the fifteenth character from the first fourteen:
// base-36 values weighted alternately 1 and 2, each product folded as
// quotient plus remainder by 36, and the check is what brings the sum to a
// multiple of 36.
func GSTINCheckChar(first14 string) (byte, error) {
	if len(first14) != 14 {
		return 0, errors.New("the check character needs exactly fourteen characters")
	}
	sum := 0
	for i := 0; i < 14; i++ {
		v := strings.IndexByte(base36, first14[i])
		if v < 0 {
			return 0, fmt.Errorf("%q is not a GSTIN character", first14[i])
		}
		product := v * (1 + i%2)
		sum += product/36 + product%36
	}
	return base36[(36-sum%36)%36], nil
}

// ValidateGSTIN checks the shape and the check character. It says nothing
// about whether the registration is active, which only the GST portal knows.
func ValidateGSTIN(gstin string) error {
	if !gstinShape.MatchString(gstin) {
		return fmt.Errorf("%q is not a GSTIN: expect 15 characters like 27AAPFU0939F1ZV", gstin)
	}
	want, err := GSTINCheckChar(gstin[:14])
	if err != nil {
		return err
	}
	if gstin[14] != want {
		return fmt.Errorf("%q fails the GSTIN check character (expected %c at the end): look for a mistyped character", gstin, want)
	}
	return nil
}

// StateCode is the first two digits; PAN is characters 3 to 12.
func StateCode(gstin string) string {
	if len(gstin) < 2 {
		return ""
	}
	return gstin[:2]
}

func PAN(gstin string) string {
	if len(gstin) < 12 {
		return ""
	}
	return gstin[2:12]
}
