interface LoadingSpinnerProps {
  message?: string;
  fullScreen?: boolean;
}

function LoadingSpinner({ message = "Loading...", fullScreen = true }: LoadingSpinnerProps) {
  const containerClass = fullScreen
    ? "min-h-screen bg-gray-900 text-white flex flex-col items-center justify-center"
    : "flex flex-col items-center justify-center py-8";

  return (
    <div className={containerClass}>
      {/* Spinner */}
      <div className="w-10 h-10 border-4 border-gray-600 border-t-blue-500 rounded-full animate-spin"></div>
      {/* Message */}
      <p className="mt-4 text-gray-400">{message}</p>
    </div>
  );
}

export default LoadingSpinner;
