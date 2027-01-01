package app

import (
	"context"
	"errors"
	"fmt"
	"mime"
	"net/http"
	"os"
	"path/filepath"
	"strings"

	"github.com/Chansovisoth/Bonghos/internal/download"
	"github.com/Chansovisoth/Bonghos/internal/files"
	"github.com/Chansovisoth/Bonghos/internal/game"
	"github.com/Chansovisoth/Bonghos/internal/instance"
	"github.com/Chansovisoth/Bonghos/internal/minecraft"
	"github.com/Chansovisoth/Bonghos/internal/operations"
	"github.com/Chansovisoth/Bonghos/internal/security"
)

type updateSource struct {
	Method  string `json:"method"`
	Version string `json:"version"`
	URL     string `json:"url"`
	Path    string `json:"path"`
}

func readUpdateSource(r *http.Request, edition string) (updateSource, error) {
	mediaType, _, _ := mime.ParseMediaType(r.Header.Get("Content-Type"))
	if edition == game.Terraria && mediaType == "multipart/form-data" {
		return updateSource{}, errors.New("select the official Terraria release")
	}
	if mediaType == "multipart/form-data" {
		return updateSource{Method: "upload"}, nil
	}
	var source updateSource
	if err := readJSON(r, &source, 1<<16); err != nil {
		return source, errors.New("invalid update source")
	}
	// Older clients post just a version for an official Vanilla update.
	if source.Method == "" && source.Version != "" {
		source.Method = "official"
	}
	if edition == game.Terraria && source.Method != "official" {
		return source, errors.New("select the official Terraria release")
	}
	switch source.Method {
	case "official":
		if (edition != game.VanillaJava && edition != game.PaperJava && edition != game.Terraria && edition != game.Bedrock) || source.Version == "" || source.URL != "" || source.Path != "" {
			return source, errors.New("select a published server release")
		}
	case "url":
		if source.URL == "" || source.Version != "" || source.Path != "" {
			return source, errors.New("enter a direct download URL")
		}
	case "local", "dir":
		source.Path = strings.TrimSpace(source.Path)
		if !filepath.IsAbs(source.Path) || strings.ContainsAny(source.Path, "\x00\r\n") || source.Version != "" || source.URL != "" {
			return source, errors.New("enter an absolute source path on the Bonghos host")
		}
	default:
		return source, errors.New("choose an update method")
	}
	return source, nil
}

func (a *App) prepareUpdateSource(ctx context.Context, p *preparedServerUpdate, inst *instance.Instance, source updateSource, w http.ResponseWriter, r *http.Request) error {
	id := p.Review.OperationID
	stage := a.updateStage(id)
	archive := filepath.Join(stage, "archive")
	extracted := filepath.Join(stage, "extracted")
	limits := files.Limits{MaxBytes: a.Cfg.MaxArchiveBytes, MaxFiles: a.Cfg.MaxArchiveFiles, FreeSpaceReserve: a.Cfg.FreeSpaceReserveMB << 20}
	switch source.Method {
	case "official":
		if inst.ServerType == game.Bedrock {
			if !newerBedrockVersion(inst.MinecraftVersion, source.Version) {
				return errors.New("select a newer Bedrock release")
			}
			artifact, err := resolveOfficialArtifact(ctx, officialSetup{ServerType: game.Bedrock, Version: source.Version}, false, limits.MaxBytes)
			if err != nil {
				return err
			}
			if err := a.downloadOfficial(ctx, id, artifact, archive); err != nil {
				return err
			}
			p.Review.Target.MinecraftVersion = artifact.Version
			p.Review.Target.GameVersion = artifact.Version
			break
		}
		if inst.ServerType == game.Terraria {
			if !newerTerrariaVersion(inst.GameVersion, source.Version) {
				return errors.New("select a newer Terraria PC release")
			}
			artifact, err := resolveOfficialArtifact(ctx, officialSetup{ServerType: game.Terraria, Version: source.Version}, false, limits.MaxBytes)
			if err != nil {
				return err
			}
			if err := a.downloadOfficial(ctx, id, artifact, archive); err != nil {
				return err
			}
			p.Review.Target.GameVersion = artifact.Version
			break
		}
		if inst.ServerType == game.PaperJava {
			return a.preparePaperUpdate(ctx, p, inst, source.Version)
		}
		return a.prepareVanillaUpdate(ctx, p, inst, source.Version, "")
	case "upload":
		if err := a.receiveUpdateUpload(ctx, p, archive, w, r); err != nil {
			return err
		}
	case "url":
		u, err := download.ValidateURL(source.URL, a.archiveDownloadOptions())
		if err != nil {
			return errors.New("enter a valid direct download URL allowed by this host")
		}
		p.Review.Archive = u.Hostname()
		a.Operations.SetStage(id, operations.StageConnecting, "Connecting to "+u.Hostname())
		result, err := a.fetchServerArchive(ctx, id, source.URL, stage)
		if err != nil {
			return err
		}
		archive = result.Path
	case "local", "dir":
		src, err := filepath.EvalSymlinks(source.Path)
		if err != nil {
			return errors.New("update source not found or unreadable")
		}
		p.Review.Archive = filepath.Base(src)
		if source.Method == "dir" {
			if err := a.stageUpdateFolder(ctx, inst, id, src, extracted, limits); err != nil {
				return err
			}
		} else {
			if err := protectInternalStorage(a.Home, src); err != nil {
				return err
			}
			a.Operations.SetStage(id, "copying_update_source", "Copying the update file")
			if err := copyFileProgress(ctx, src, archive, limits.MaxBytes, limits.FreeSpaceReserve, func(done, total int64) {
				a.Operations.Progress(id, done, total)
			}); err != nil {
				return err
			}
		}
	}

	if source.Method != "dir" {
		if inspection, isZip := minecraft.InspectZipPack(archive, a.Cfg.MaxArchiveFiles); isZip {
			if inspection.Refuse {
				return errors.New(inspection.Reason)
			}
			if inspection.Kind == minecraft.PackModrinth {
				return errors.New("a .mrpack cannot be applied as an in-place update yet (labelled unsupported); create a new Modded server from the .mrpack, or update with a server-pack archive")
			}
		}
		if inst.ServerType == game.VanillaJava && vanillaJarVersion(archive) != "" {
			return a.prepareVanillaUpdate(ctx, p, inst, "", archive)
		}
		a.Operations.Progress(id, 0, 0)
		a.Operations.SetStage(id, operations.StageExtracting, "Extracting the server archive")
		var report func(int64)
		if err := files.ExtractWithProgress(ctx, archive, extracted, limits, func(done, total int64) {
			if report == nil {
				report = a.updateByteProgress(id, total)
			}
			report(done)
		}); err != nil {
			return fmt.Errorf("cannot open server archive: %w", err)
		}
		if err := os.Remove(archive); err != nil {
			return err
		}
	}
	a.Operations.SetStage(id, operations.StageValidating, "Checking the server files")
	a.Operations.Progress(id, 0, 0)
	if inst.ServerType == game.Terraria {
		profile, _ := game.Lookup(game.Terraria)
		source := filepath.Join(profile.Root(extracted), game.DistributionFolder())
		if game.TerrariaVersion(source) != p.Review.Target.GameVersion {
			return errors.New("unexpected Terraria update version")
		}
		if err := files.ValidateTree(source); err != nil {
			return err
		}
		rel, err := filepath.Rel(stage, source)
		p.PackRoot = rel
		return err
	}
	root, err := files.FindServerRoot(extracted)
	if err != nil {
		return err
	}
	if inspection := minecraft.InspectPackDir(root); inspection.Refuse {
		return errors.New(inspection.Reason)
	} else if inspection.Kind == minecraft.PackModrinth {
		return errors.New("a .mrpack cannot be applied as an in-place update yet (labelled unsupported); create a new Modded server from the .mrpack, or update with a server-pack archive")
	}
	if err := files.ValidateTree(root); err != nil {
		return err
	}
	if inst.ServerType == game.VanillaJava {
		return a.prepareVanillaUpdate(ctx, p, inst, "", filepath.Join(root, "server.jar"))
	}
	if inst.ServerType == game.PaperJava {
		return errors.New("update Paper with the official Paper release option so the build is pinned and SHA-256 verified; archive updates are not accepted for Paper")
	}
	if inst.ServerType == game.Bedrock {
		version, err := bedrockPackVersion(root)
		if err != nil {
			return err
		}
		if version != "" && source.Method != "official" {
			p.Review.Target.MinecraftVersion = version
			p.Review.Target.GameVersion = version
		}
		rel, err := filepath.Rel(stage, root)
		p.PackRoot = rel
		return err
	}
	return a.prepareModdedUpdate(ctx, p, inst, root)
}

func (a *App) stageUpdateFolder(ctx context.Context, inst *instance.Instance, id, src, dest string, limits files.Limits) error {
	server, err := filepath.EvalSymlinks(inst.AbsoluteDir(a.Home))
	if err != nil {
		return err
	}
	if security.WithinRoot(server, src) || security.WithinRoot(src, server) {
		return errors.New("choose an update folder separate from the installed server")
	}
	unlock, err := a.lockImportSource(src, "copy")
	if err != nil {
		return err
	}
	defer unlock()
	if len(minecraft.FindRunningJavaIn(src)) != 0 {
		return errors.New("stop the server in the source folder before copying it")
	}
	a.Operations.SetStage(id, "copying_update_source", "Copying the update folder")
	if inst.ServerType == game.Bedrock {
		return files.StageDirectory(ctx, src, dest, limits, a.updateByteProgress(id, files.DirSize(src)))
	}
	if inst.ServerType == game.VanillaJava {
		if err := os.Mkdir(dest, 0o700); err != nil {
			return err
		}
		return copyFileProgress(ctx, filepath.Join(src, "server.jar"), filepath.Join(dest, "server.jar"),
			limits.MaxBytes, limits.FreeSpaceReserve, func(done, total int64) { a.Operations.Progress(id, done, total) })
	}
	return files.StageDirectory(ctx, src, dest, limits, a.updateByteProgress(id, files.DirSize(src)))
}
