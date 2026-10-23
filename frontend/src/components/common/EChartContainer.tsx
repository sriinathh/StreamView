import React, { useEffect, useRef } from 'react';
import * as echarts from 'echarts';
import { useTheme } from '../../context/ThemeContext';

interface EChartContainerProps {
  option: echarts.EChartsOption;
  height?: string | number;
  loading?: boolean;
}

export const EChartContainer: React.FC<EChartContainerProps> = ({
  option,
  height = '300px',
  loading = false,
}) => {
  const chartRef = useRef<HTMLDivElement | null>(null);
  const chartInstance = useRef<echarts.EChartsType | null>(null);
  const { theme } = useTheme();

  useEffect(() => {
    if (!chartRef.current) return;

    // Dispose existing if theme changed
    if (chartInstance.current) {
      chartInstance.current.dispose();
    }

    const instance = echarts.init(chartRef.current, theme === 'dark' ? 'dark' : undefined, {
      renderer: 'canvas',
    });
    chartInstance.current = instance;

    const resizeObserver = new ResizeObserver(() => {
      instance.resize();
    });
    resizeObserver.observe(chartRef.current);

    return () => {
      resizeObserver.disconnect();
      instance.dispose();
      chartInstance.current = null;
    };
  }, [theme]);

  useEffect(() => {
    if (!chartInstance.current) return;
    if (loading) {
      chartInstance.current.showLoading({
        color: '#2563eb',
        textColor: theme === 'dark' ? '#94a3b8' : '#64748b',
        maskColor: theme === 'dark' ? 'rgba(18, 25, 39, 0.7)' : 'rgba(255, 255, 255, 0.7)',
      });
    } else {
      chartInstance.current.hideLoading();
      chartInstance.current.setOption(option, true);
    }
  }, [option, loading, theme]);

  return (
    <div
      ref={chartRef}
      style={{
        width: '100%',
        height,
        minHeight: typeof height === 'number' ? `${height}px` : height,
      }}
    />
  );
};
