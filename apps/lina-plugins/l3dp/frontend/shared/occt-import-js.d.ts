declare module "occt-import-js" {
  import type { CADModule } from "./model-preview-decode";
  export default function createOCCT(options: {
    locateFile: (path: string) => string;
    print?: (message: string) => void;
    printErr?: (message: string) => void;
  }): Promise<CADModule>;
}
