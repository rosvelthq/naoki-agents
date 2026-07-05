package environments

import (
	"context"
	"fmt"
	"strings"

	"naokiagents/service/core/ports/output"
)

// PatchNextPreviewDevOrigins sets allowedDevOrigins (hostname) and serverActions.allowedOrigins (host:port).
func PatchNextPreviewDevOrigins(
	ctx context.Context,
	env output.Environment,
	workingDir string,
	devHostname string,
	devHostPort string,
) error {
	devHostname = strings.TrimSpace(devHostname)
	devHostPort = strings.TrimSpace(devHostPort)
	if devHostname == "" {
		return nil
	}
	if devHostPort == "" {
		devHostPort = devHostname
	}
	script := fmt.Sprintf(`const fs=require("fs");const path=require("path");
const devHostname=%q;
const devHostPort=%q;
const devOriginsLit=JSON.stringify([devHostname]);
const actionOriginsLit=JSON.stringify([devHostPort]);
const block="  allowedDevOrigins: "+devOriginsLit+",\n"+
  "  experimental: {\n    serverActions: {\n      allowedOrigins: "+actionOriginsLit+",\n    },\n  },\n";
const files=["next.config.ts","next.config.js","next.config.mjs"];
const pkgPath=path.join(%q,"package.json");
if(!fs.existsSync(pkgPath))process.exit(0);
const pkg=JSON.parse(fs.readFileSync(pkgPath,"utf8"));
if(!pkg.dependencies?.next&&!pkg.devDependencies?.next)process.exit(0);
for(const f of files){
  const p=path.join(%q,f);
  if(!fs.existsSync(p))continue;
  let src=fs.readFileSync(p,"utf8");
  if(src.includes("allowedDevOrigins")){
    src=src.replace(/allowedDevOrigins:\s*\[[^\]]*\]/,"allowedDevOrigins: "+devOriginsLit);
    src=src.replace(/allowedOrigins:\s*\[[^\]]*\]/g,(m,i,all)=> {
      const before=all.slice(0,i);
      return before.includes("serverActions")? "allowedOrigins: "+actionOriginsLit : m;
    });
  }else if(/const\s+\w+\s*:\s*NextConfig\s*=\s*\{/.test(src)){
    src=src.replace(/(const\s+\w+\s*:\s*NextConfig\s*=\s*\{\n)/,"$1"+block);
  }else if(/const\s+\w+\s*=\s*\{/.test(src)){
    src=src.replace(/(const\s+\w+\s*=\s*\{\n)/,"$1"+block);
  }else if(/module\.exports\s*=\s*\{/.test(src)){
    src=src.replace(/(module\.exports\s*=\s*\{\n)/,"$1"+block);
  }else{
    continue;
  }
  fs.writeFileSync(p,src);
  process.exit(0);
}`, devHostname, devHostPort, workingDir, workingDir)

	res, err := env.Exec(ctx, []string{"node", "-e", script}, workingDir)
	if err != nil {
		return err
	}
	if res.ExitCode != 0 {
		return fmt.Errorf("patch next.config exit %d: %s", res.ExitCode, strings.TrimSpace(res.Stderr))
	}
	return nil
}

// PatchNextDevBind ensures npm run dev binds 0.0.0.0 inside the container.
func PatchNextDevBind(ctx context.Context, env output.Environment, workingDir string) error {
	script := fmt.Sprintf(`const fs=require("fs");const path=require("path");
const p=path.join(%q,"package.json");
if(!fs.existsSync(p))process.exit(0);
const pkg=JSON.parse(fs.readFileSync(p,"utf8"));
const dev=pkg.scripts?.dev;
if(typeof dev!=="string"||!dev.includes("next dev"))process.exit(0);
if(dev.includes("--hostname")||dev.includes("-H "))process.exit(0);
pkg.scripts.dev=dev.replace(/next dev\b/,"next dev --hostname 0.0.0.0");
fs.writeFileSync(p,JSON.stringify(pkg,null,2)+"\n");`, workingDir)
	res, err := env.Exec(ctx, []string{"node", "-e", script}, workingDir)
	if err != nil {
		return err
	}
	if res.ExitCode != 0 {
		return fmt.Errorf("patch package.json dev script exit %d: %s", res.ExitCode, strings.TrimSpace(res.Stderr))
	}
	return nil
}
