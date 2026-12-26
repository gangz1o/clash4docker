import { AlertTriangle, CheckCircle2, Info, XCircle } from 'lucide-react';
import { Toaster } from 'sonner';
import { useTheme } from '@/context/ThemeContext';

export function ToastViewport() {
  const { theme } = useTheme();

  return (
    <Toaster
      theme={theme}
      position="bottom-right"
      closeButton
      visibleToasts={4}
      gap={8}
      offset={{ bottom: 16, right: 16 }}
      mobileOffset={{ bottom: 76, left: 12, right: 12 }}
      toastOptions={{
        classNames: {
          toast: 'glash-toast',
        },
      }}
      icons={{
        success: <CheckCircle2 className="w-4 h-4 text-st-ok-tx shrink-0" />,
        error: <XCircle className="w-4 h-4 text-st-err-tx shrink-0" />,
        warning: <AlertTriangle className="w-4 h-4 text-st-warn-tx shrink-0" />,
        info: <Info className="w-4 h-4 text-st-info-tx shrink-0" />,
      }}
    />
  );
}
