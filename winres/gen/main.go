// Génère ../../rsrc_windows_amd64.syso : icône, informations de version et
// manifeste Windows du programme. Usage : go run . (depuis winres/gen)
package main

import (
	"image"
	_ "image/png"
	"log"
	"os"

	"github.com/tc-hib/winres"
	"github.com/tc-hib/winres/version"
)

const ver = "1.2.0.0"

func main() {
	rs := winres.ResourceSet{}

	f, err := os.Open("../icon.png")
	if err != nil {
		log.Fatal(err)
	}
	img, _, err := image.Decode(f)
	f.Close()
	if err != nil {
		log.Fatal(err)
	}
	icon, err := winres.NewIconFromResizedImage(img, nil)
	if err != nil {
		log.Fatal(err)
	}
	rs.SetIcon(winres.ID(1), icon)

	rs.SetManifest(winres.AppManifest{
		Identity:            winres.AssemblyIdentity{Name: "WiFiLyceesBFC", Version: [4]uint16{1, 2, 0, 0}},
		Description:         "WiFi Lycées BFC",
		Compatibility:       winres.Win10AndAbove,
		ExecutionLevel:      winres.AsInvoker, // jamais de droits administrateur
		DPIAwareness:        winres.DPIPerMonitorV2,
		UseCommonControlsV6: true,
	})

	vi := version.Info{}
	vi.SetFileVersion(ver)
	vi.SetProductVersion(ver)
	for k, v := range map[string]string{
		version.ProductName:      "WiFi Lycées BFC",
		version.FileDescription:  "WiFi Lycées BFC - connexion automatique au WiFi des lycées de Bourgogne-Franche-Comté",
		version.CompanyName:      "WiFi Lycées BFC (projet open source)",
		version.LegalCopyright:   "Licence MIT",
		version.OriginalFilename: "WiFiLyceesBFC.exe",
		version.InternalName:     "WiFiLyceesBFC",
	} {
		if err := vi.Set(0x040C, k, v); err != nil { // 0x040C = français
			log.Fatal(err)
		}
	}
	rs.SetVersionInfo(vi)

	out, err := os.Create("../../rsrc_windows_amd64.syso")
	if err != nil {
		log.Fatal(err)
	}
	defer out.Close()
	if err := rs.WriteObject(out, winres.ArchAMD64); err != nil {
		log.Fatal(err)
	}
}
