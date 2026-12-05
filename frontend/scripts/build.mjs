import { cp, mkdir, rm } from "node:fs/promises";
import { spawn } from "node:child_process";
import * as esbuild from "esbuild";

const serve = process.argv.includes("--serve");
await rm("dist", { recursive: true, force: true });
await mkdir("dist", { recursive: true });
await cp("public", "dist", { recursive: true });

const css = ["-i", "src/styles.css", "-o", "dist/app.css", serve ? "--watch=always" : "--minify"];
const options = {
  entryPoints: ["src/main.tsx"],
  outfile: "dist/app.js",
  bundle: true,
  format: "esm",
  target: "es2022",
  jsx: "automatic",
  minify: !serve,
  sourcemap: serve,
  define: { "process.env.NODE_ENV": JSON.stringify(serve ? "development" : "production") },
};

const tailwind = spawn("tailwindcss", css, { stdio: "inherit", shell: process.platform === "win32" });
if (serve) {
  const ctx = await esbuild.context(options);
  await ctx.watch();
  // Proxy /api to the backend so the browser stays same-origin.
  const { port } = await ctx.serve({ servedir: "dist", host: "127.0.0.1", port: 5174 });
  const http = await import("node:http");
  http
    .createServer((req, res) => {
      const target = req.url.startsWith("/api/") ? 8080 : port;
      const up = http.request({ host: "127.0.0.1", port: target, path: req.url, method: req.method, headers: req.headers }, (r) => {
        res.writeHead(r.statusCode, r.headers);
        r.pipe(res);
      });
      up.on("error", () => res.writeHead(502).end());
      req.pipe(up);
    })
    .listen(5173, "127.0.0.1", () => console.log("http://127.0.0.1:5173"));
} else {
  await esbuild.build(options);
  const code = await new Promise((resolve, reject) => tailwind.on("exit", resolve).on("error", reject));
  if (code !== 0) process.exit(1);
}
