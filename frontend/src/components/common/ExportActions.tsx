import React from 'react';
import { Download, FileText, Printer } from 'lucide-react';
import { exportToCsv, exportToJson } from '../../services/api';

interface ExportActionsProps {
  filename: string;
  data: Record<string, any>[] | any;
  title?: string;
  disableCsv?: boolean;
}

export const ExportActions: React.FC<ExportActionsProps> = ({
  filename,
  data,
  title = 'Export Data',
  disableCsv = false,
}) => {
  const handleCsvDownload = () => {
    if (Array.isArray(data)) {
      exportToCsv(filename, data);
    } else if (data && typeof data === 'object') {
      const rows = data.rows ? data.rows : [data];
      exportToCsv(filename, rows);
    }
  };

  const handleJsonDownload = () => {
    exportToJson(filename, data);
  };

  const handlePrint = () => {
    window.print();
  };

  return (
    <div className="export-action-group no-print" title={title}>
      {!disableCsv && (
        <button
          type="button"
          className="btn btn-sm btn-ghost"
          onClick={handleCsvDownload}
          title="Export table as CSV"
        >
          <FileText size={14} />
          <span>CSV</span>
        </button>
      )}
      <button
        type="button"
        className="btn btn-sm btn-ghost"
        onClick={handleJsonDownload}
        title="Export raw data as JSON"
      >
        <Download size={14} />
        <span>JSON</span>
      </button>
      <button
        type="button"
        className="btn btn-sm btn-ghost"
        onClick={handlePrint}
        title="Print this view or report"
      >
        <Printer size={14} />
        <span>Print</span>
      </button>
    </div>
  );
};
