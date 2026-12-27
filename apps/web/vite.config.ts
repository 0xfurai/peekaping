import { readdirSync, readFileSync, writeFileSync } from "fs";
import path from "path";
import { gzipSync } from "zlib";
import tailwindcss from "@tailwindcss/vite";
import react from "@vitejs/plugin-react-swc";
import { defineConfig, loadEnv, type Plugin } from "vite";

// Writes a gzipped copy beside each script and stylesheet of the build. The Go gateway and nginx send
// the copy to browsers that take gzip, so that neither compresses the same file for each visitor.
const gzipAssets = (): Plugin => {
  let assets = "";
  return {
    name: "gzip-assets",
    apply: "build",
    configResolved: ({ root, build }) => {
      assets = path.resolve(root, build.outDir, build.assetsDir);
    },
    closeBundle: () => {
      for (const name of readdirSync(assets)) {
        if (!/\.(js|css)$/.test(name)) continue;
        const file = path.join(assets, name);
        writeFileSync(`${file}.gz`, gzipSync(readFileSync(file), { level: 9 }));
      }
    },
  };
};

export default defineConfig(({ mode }) => {
  const env = loadEnv(mode, process.cwd(), "");

  return {
    plugins: [react(), tailwindcss(), gzipAssets()],
    resolve: {
      alias: {
        "@": path.resolve(__dirname, "./src"),
      },
    },
    server: {
      proxy: {
        "/socket.io": {
          target: env.API_URL ?? "http://localhost:8034",
          ws: true,
          changeOrigin: true,
        },
        "/api": {
          target: env.API_URL ?? "http://localhost:8034",
          changeOrigin: true,
          configure: (proxy, options) => {
            proxy.on("proxyReq", (_, req) => {
              console.log(
                `[PROXY] ${req.method} ${req.url} -> ${options.target}`
              );
            });

            proxy.on("proxyRes", (proxyRes, req) => {
              console.log(
                `[PROXY RESPONSE] ${req.method} ${req.url} <- ${options.target} (${proxyRes.statusCode})`
              );
            });

            proxy.on("error", (err, req) => {
              console.error(
                `[PROXY ERROR] ${req.method} ${req.url}:`,
                err.message
              );
            });
          },
        },
      },
    },
  };
});
