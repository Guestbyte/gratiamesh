import { beforeEach, describe, expect, it, vi } from "vitest";

vi.mock("fs", () => ({
  existsSync: vi.fn(),
  readFileSync: vi.fn(),
}));

import { existsSync, readFileSync } from "fs";
import { readSofiaVersionFromRepoRoot } from "./read-root-version";

describe("readSofiaVersionFromRepoRoot", () => {
  beforeEach(() => {
    vi.mocked(existsSync).mockReset();
    vi.mocked(readFileSync).mockReset();
  });

  it("returns first non-empty line when a candidate exists", () => {
    vi.mocked(existsSync).mockReturnValue(true);
    vi.mocked(readFileSync).mockReturnValue("2.4.1\n");

    expect(readSofiaVersionFromRepoRoot()).toBe("2.4.1");
  });

  it("trims whitespace from the version line", () => {
    vi.mocked(existsSync).mockReturnValue(true);
    vi.mocked(readFileSync).mockReturnValue("  0.9.0  \r\n");

    expect(readSofiaVersionFromRepoRoot()).toBe("0.9.0");
  });

  it("returns empty string when file is only blank lines", () => {
    vi.mocked(existsSync).mockReturnValue(true);
    vi.mocked(readFileSync).mockReturnValue("  \n\t\n");

    expect(readSofiaVersionFromRepoRoot()).toBe("");
  });

  it("returns empty string when no candidate file exists", () => {
    vi.mocked(existsSync).mockReturnValue(false);

    expect(readSofiaVersionFromRepoRoot()).toBe("");
  });
});
