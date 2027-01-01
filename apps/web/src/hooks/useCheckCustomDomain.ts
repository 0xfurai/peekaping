import { getStatusPagesDomainByDomainOptions, getStatusPagesSlugBySlugQueryKey } from "@/api/@tanstack/react-query.gen";
import { useQuery, useQueryClient } from "@tanstack/react-query";
import { useEffect } from "react";
import { useSettledError } from "@/hooks/useSettledError";
import { isStatusPageUnavailable } from "@/lib/admin-workspaces";
import { lockedStatusPage } from "@/lib/status-page-lock";

export const useCheckCustomDomain = (domain: string) => {
  const queryClient = useQueryClient();

  const { data: customDomain, isFetched, isPending, error: latestError } = useQuery({
    ...getStatusPagesDomainByDomainOptions({
      path: {
        domain,
      },
    }),
    refetchOnWindowFocus: false,
  });

  const error = useSettledError(domain, { isPending, isFetched, error: latestError });

  useEffect(() => {
    if (customDomain?.data?.slug) {
      queryClient.setQueryData(
        getStatusPagesSlugBySlugQueryKey({
          path: {
            slug: customDomain.data.slug,
          },
        }),
        customDomain
      );
    }
  }, [customDomain, queryClient]);

  return {
    // The slug of the domain's status page. One with a password tells its slug alone, and the page at
    // that slug asks for the password.
    slug: lockedStatusPage(error) ?? customDomain?.data?.slug,
    isFetched,
    // The domain is a status page's whose workspace is suspended
    unavailable: isStatusPageUnavailable(error),
  };
};
