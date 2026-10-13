import { useState, type ChangeEvent } from "react";
import { Eye, EyeOff } from "lucide-react";

function PasswordInput({
  name,
  placeholder,
  value,
  onChangeHandler,
  disabled,
  error,
}: {
  name: string;
  placeholder: string;
  value: string;
  onChangeHandler: (e: ChangeEvent<HTMLInputElement>) => void;
  disabled: boolean;
  error: string | undefined;
}) {
  const [showPassword, setShowPassword] = useState(false);

  const togglePasswordVisibility = () => {
    setShowPassword((prev) => !prev);
  };

  return (
    <div>
      <div className="relative">
        <input
          name={name}
          type={showPassword ? "text" : "password"}
          placeholder={placeholder}
          value={value}
          onChange={onChangeHandler}
          disabled={disabled}
          className="w-full p-3 rounded bg-gray-700 disabled:opacity-50 pr-10"
        />
        <button
          type="button"
          onClick={togglePasswordVisibility}
          className="absolute right-3 top-1/2 -translate-y-1/2 text-gray-400 hover:text-white"
        >
          {showPassword ? <EyeOff size={20} /> : <Eye size={20} />}
        </button>
      </div>
      {error && <p className="text-red-400 text-sm mt-1">{error}</p>}
    </div>
  );
}

export default PasswordInput;
