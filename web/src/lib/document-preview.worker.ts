import mammoth from "mammoth/mammoth.browser";
import ExcelJS from "exceljs";
import { checkOfficeZip } from "./preview-security";

self.onmessage = async (
  event: MessageEvent<{ buffer: ArrayBuffer; format: "docx" | "xlsx" }>,
) => {
  try {
    checkOfficeZip(event.data.buffer);
    if (event.data.format === "docx") {
      const result = await mammoth.convertToHtml(
        { arrayBuffer: event.data.buffer },
        {
          externalFileAccess: false,
          convertImage: mammoth.images.imgElement(async () => ({ src: "" })),
        },
      );
      if (result.value.length > 4 * 1048576)
        throw new Error("文档正文超过预览限额。");
      self.postMessage({ html: result.value });
    } else {
      const workbook = new ExcelJS.Workbook();
      await workbook.xlsx.load(event.data.buffer);
      if (workbook.worksheets.length > 100)
        throw new Error("工作表数量超过预览限额。");
      let cells = 0,
        characters = 0;
      const sheets = workbook.worksheets.map((sheet) => {
        if (sheet.rowCount > 10000) throw new Error("工作表行数超过预览限额。");
        const rows = Array.from({ length: sheet.rowCount }, (_, index) =>
          Array.from(
            { length: Math.min(50, sheet.columnCount) },
            (_, column) => {
              if (++cells > 200000) throw new Error("单元格数量超过预览限额。");
              const cell = sheet.getRow(index + 1).getCell(column + 1),
                value = cell.value;
              if (
                value &&
                typeof value === "object" &&
                "formula" in value &&
                value.result === undefined
              )
                return "公式未计算";
              const text = cell.text.slice(0, 4000);
              characters += text.length;
              if (characters > 4 * 1048576)
                throw new Error("表格正文超过预览限额。");
              return text;
            },
          ),
        );
        return { name: sheet.name, rows };
      });
      self.postMessage({ sheets });
    }
  } catch (error) {
    self.postMessage({
      error: error instanceof Error ? error.message : "文档无法解析。",
    });
  }
};
