import ky, { HTTPError } from "ky";

import { type User } from "~/types/User";

export type ApiResponse = {
    statusCode: number;
    statusMessage: string;
    message: string;
    data?: Record<string, unknown>;
};

export interface UserResponse extends ApiResponse {
    data: {
        user: User;
    };
}

export type ErrorResponse = {
    statusCode: number;
    statusMessage: string;
    message: string;
};

export function isOkResponse<T extends ApiResponse>(response: T | ErrorResponse): response is T {
    return response.statusCode >= 200 && response.statusCode < 400;
}

export function isErrorResponse<T extends ErrorResponse>(response: ApiResponse | T): response is T {
    return !isOkResponse(response);
}

export class ApiService {
    api: typeof ky;
    baseUrl: string;

    /**
     * Create Ky instance with base URL
     * @param resource which resource to use (eg. "auth", "users", "images")
     * @param version defaults to v2
     */
    constructor(resource: string, version = 2) {
        this.baseUrl = `${import.meta.env.VITE_HOST}/api/v${version}/${resource}`;
        this.api = ky.create({
            prefixUrl: this.baseUrl,
        });
    }

    async handleError(error: unknown): Promise<ErrorResponse> {
        if (error instanceof HTTPError) {
            return error.response.json();
        }

        // Default error message
        return {
            statusCode: 500,
            statusMessage: "Internal Server Error",
            message: "Something went wrong",
        };
    }
}
